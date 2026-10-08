package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/shisno2/MeowSTT/pkg/config"
	"github.com/shisno2/MeowSTT/pkg/dns"
	"github.com/shisno2/MeowSTT/pkg/logging"
	"github.com/shisno2/MeowSTT/pkg/network"
	"github.com/shisno2/MeowSTT/pkg/profile"
	"github.com/shisno2/MeowSTT/pkg/protocol"
	_ "github.com/shisno2/MeowSTT/pkg/protocol/vless"
	"github.com/shisno2/MeowSTT/pkg/routing"
	"github.com/shisno2/MeowSTT/pkg/statistics"
	"github.com/shisno2/MeowSTT/pkg/transport"
	"github.com/shisno2/MeowSTT/pkg/tun"
)

var (
	ErrAlreadyStarted = errors.New("engine already started")
	ErrNotRunning     = errors.New("engine not running")
)

// Engine is the central orchestration engine for MeowSTT.
type Engine struct {
	cfg       *config.Config
	stats     *statistics.Manager
	router    *routing.Router
	dnsServer *dns.Server
	transport transport.Transport
	logger    *logging.Logger

	protoMgr      *protocol.Manager
	activeProfile *profile.ServerProfile
	activeSession protocol.Session

	tcpServer *network.TCPServer
	udpServer *network.UDPServer
	tunDevice tun.Device

	mu        sync.RWMutex
	ctx       context.Context
	cancel    context.CancelFunc
	isRunning bool
}

// NewEngine creates an unstarted instance of the network engine.
func NewEngine(cfg *config.Config) (*Engine, error) {
	if cfg == nil {
		cfg = config.DefaultConfig()
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid engine config: %w", err)
	}

	stats := statistics.NewManager()
	router := routing.NewRouter(routing.Action(cfg.Routing.DefaultAction))

	for _, r := range cfg.Routing.Rules {
		_ = router.ParseAndAddRule(r.Name, routing.Action(r.Action), r.CIDRs, r.Domains, r.Ports, routing.Protocol(r.Protocol))
	}

	dnsServer := dns.NewServer(dns.Config{
		Upstreams: cfg.DNS.Upstreams,
		Timeout:   time.Duration(cfg.DNS.TimeoutSec) * time.Second,
		CacheTTL:  time.Duration(cfg.DNS.CacheTTLSec) * time.Second,
	})

	directTrans := transport.NewDirectTransport(10 * time.Second)

	return &Engine{
		cfg:       cfg,
		stats:     stats,
		router:    router,
		dnsServer: dnsServer,
		transport: directTrans,
		logger:    logging.Default,
		protoMgr:  protocol.DefaultManager,
	}, nil
}

// Start boots all subsystems.
func (e *Engine) Start() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.isRunning {
		return ErrAlreadyStarted
	}

	e.ctx, e.cancel = context.WithCancel(context.Background())

	// Start TCP Inbound
	if e.cfg.Inbounds.TCPAddr != "" {
		tcpCfg := network.TCPConfig{
			ListenAddr:     e.cfg.Inbounds.TCPAddr,
			MaxConnections: int64(e.cfg.Core.MaxOpenConnections),
			IdleTimeout:    time.Duration(e.cfg.Inbounds.IdleTimeoutSec) * time.Second,
		}
		e.tcpServer = network.NewTCPServer(tcpCfg, e.handleInboundTCP, e.stats)
		if err := e.tcpServer.Start(); err != nil {
			e.cancel()
			return fmt.Errorf("starting TCP inbound failed: %w", err)
		}
	}

	// Start UDP Inbound
	if e.cfg.Inbounds.UDPAddr != "" {
		udpCfg := network.UDPConfig{
			ListenAddr:     e.cfg.Inbounds.UDPAddr,
			SessionTimeout: time.Duration(e.cfg.Inbounds.IdleTimeoutSec) * time.Second,
			MaxSessions:    e.cfg.Core.MaxOpenConnections,
		}
		e.udpServer = network.NewUDPServer(udpCfg, e.stats, e.dialOutboundUDP)
		if err := e.udpServer.Start(); err != nil {
			if e.tcpServer != nil {
				_ = e.tcpServer.Close()
			}
			e.cancel()
			return fmt.Errorf("starting UDP inbound failed: %w", err)
		}
	}

	e.isRunning = true
	e.logger.Info("MeowSTT engine started successfully")
	return nil
}

func (e *Engine) handleInboundTCP(ctx context.Context, inbound net.Conn) {
	e.mu.RLock()
	activeSess := e.activeSession
	router := e.router
	stats := e.stats
	trans := e.transport
	e.mu.RUnlock()

	host, portStr, _ := net.SplitHostPort(inbound.RemoteAddr().String())
	var port uint16
	for _, ch := range portStr {
		port = port*10 + uint16(ch-'0')
	}

	action, _ := router.Match(routing.Target{
		Network:  "tcp",
		Host:     host,
		Port:     port,
		Protocol: routing.ProtoTCP,
	})

	if action == routing.ActionBlock {
		_ = inbound.Close()
		return
	}

	var outbound transport.Stream
	var err error

	if action == routing.ActionProxy && activeSess != nil {
		outbound, err = activeSess.OpenStream(ctx, host, port)
	} else {
		outbound, err = trans.DialStream(ctx, transport.DialOptions{
			TargetNetwork: "tcp",
			TargetAddress: inbound.RemoteAddr().String(),
		})
	}

	if err != nil {
		_ = inbound.Close()
		return
	}

	outConn, ok := outbound.(net.Conn)
	if !ok {
		_ = inbound.Close()
		_ = outbound.Close()
		return
	}

	_ = network.RelayBiDirectional(ctx, inbound, outConn, stats)
}

func (e *Engine) dialOutboundUDP(ctx context.Context, target string) (net.Conn, error) {
	if target == "" {
		target = "1.1.1.1:53"
	}
	return net.DialTimeout("udp", target, 5*time.Second)
}

// Stop gracefully shuts down listeners and sessions.
func (e *Engine) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.isRunning {
		return ErrNotRunning
	}

	e.cancel()
	if e.tcpServer != nil {
		_ = e.tcpServer.Close()
	}
	if e.udpServer != nil {
		_ = e.udpServer.Close()
	}
	if e.transport != nil {
		_ = e.transport.Close()
	}
	if e.tunDevice != nil {
		_ = e.tunDevice.Close()
		e.tunDevice = nil
	}

	e.isRunning = false
	e.logger.Info("MeowSTT engine stopped")
	return nil
}

// Reload applies updated routing and DNS rules dynamically.
func (e *Engine) Reload(newCfg *config.Config) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if err := newCfg.Validate(); err != nil {
		return err
	}

	e.cfg = newCfg

	// Reload routing table
	e.router.Reset()
	for _, r := range newCfg.Routing.Rules {
		_ = e.router.ParseAndAddRule(r.Name, routing.Action(r.Action), r.CIDRs, r.Domains, r.Ports, routing.Protocol(r.Protocol))
	}

	// Flush DNS cache
	e.dnsServer.ClearCache()
	e.logger.Info("MeowSTT engine reloaded successfully")
	return nil
}

// SetProfile switches the active outbound server profile (e.g. VLESS or MeowS server).
func (e *Engine) SetProfile(prof *profile.ServerProfile) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if prof == nil {
		if e.activeSession != nil {
			_ = e.activeSession.Close()
			e.activeSession = nil
		}
		e.activeProfile = nil
		return nil
	}

	if err := prof.Validate(); err != nil {
		return err
	}

	adapter, err := e.protoMgr.Get(prof.Protocol)
	if err != nil {
		return err
	}

	// Select appropriate transport from registry based on profile
	tr, ok := transport.DefaultRegistry.Get(prof.Transport)
	if !ok {
		tr = e.transport // Fallback to engine direct transport
	}

	sessCtx := e.ctx
	if sessCtx == nil {
		sessCtx = context.Background()
	}

	sess, err := adapter.Connect(sessCtx, prof, tr)
	if err != nil {
		return fmt.Errorf("connect adapter %s failed: %w", prof.Protocol, err)
	}

	if e.activeSession != nil {
		_ = e.activeSession.Close()
	}

	e.activeProfile = prof
	e.activeSession = sess
	e.logger.Info("Active profile switched to: %s", prof.SafeLogSummary())
	return nil
}

// GetProfile returns a copy of the active profile (without leaking secrets) or nil.
func (e *Engine) GetProfile() *profile.ServerProfile {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.activeProfile == nil {
		return nil
	}
	cp := *e.activeProfile
	cp.Credentials = profile.Credentials{} // Never expose credentials
	return &cp
}

// Stats returns the real-time statistics snapshot.
func (e *Engine) Stats() statistics.Snapshot {
	return e.stats.Snapshot()
}

// IsRunning reports if engine is currently operating.
func (e *Engine) IsRunning() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.isRunning
}

// StartTUN activates the virtual TUN interface using the provided configuration.
func (e *Engine) StartTUN(cfg tun.Config) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.tunDevice != nil {
		return errors.New("tun: device already active")
	}

	if cfg.Name == "" {
		cfg.Name = "meow0"
	}
	if cfg.MTU <= 0 {
		cfg.MTU = tun.DefaultMTU
	}

	dev := tun.NewMemoryDevice(cfg.Name, cfg.MTU)
	e.tunDevice = dev
	e.logger.Info("TUN interface %s initialized (MTU %d)", cfg.Name, cfg.MTU)
	return nil
}

// StopTUN deactivates the virtual TUN interface.
func (e *Engine) StopTUN() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.tunDevice == nil {
		return errors.New("tun: device not active")
	}

	err := e.tunDevice.Close()
	e.tunDevice = nil
	e.logger.Info("TUN interface deactivated")
	return err
}

// IsTUNEnabled reports whether the TUN interface is currently active.
func (e *Engine) IsTUNEnabled() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.tunDevice != nil
}
