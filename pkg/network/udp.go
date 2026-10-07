package network

import (
	"context"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shisno2/MeowSTT/pkg/buffer"
	"github.com/shisno2/MeowSTT/pkg/statistics"
)

// UDPConfig holds settings for UDP server & session tracking.
type UDPConfig struct {
	ListenAddr     string        `json:"listen_addr"`
	SessionTimeout time.Duration `json:"session_timeout"`
	MaxSessions    int           `json:"max_sessions"`
	PacketLimit    int           `json:"packet_limit"` // MTU size
}

// UDPSession represents an active UDP conversational session between client and destination.
type UDPSession struct {
	Key          string
	ClientAddr   *net.UDPAddr
	OutboundConn net.Conn
	LastActive   time.Time
	closed       int32
}

func (s *UDPSession) IsClosed() bool {
	return atomic.LoadInt32(&s.closed) == 1
}

func (s *UDPSession) Close() {
	if atomic.CompareAndSwapInt32(&s.closed, 0, 1) {
		if s.OutboundConn != nil {
			_ = s.OutboundConn.Close()
		}
	}
}

// UDPServer handles UDP packets, session multiplexing, and timeouts.
type UDPServer struct {
	cfg       UDPConfig
	stats     *statistics.Manager
	listener  *net.UDPConn
	sessions  map[string]*UDPSession
	sessionMu sync.RWMutex
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	isClosed  bool
	mu        sync.Mutex
	dialOut   func(ctx context.Context, target string) (net.Conn, error)
}

// NewUDPServer creates a new UDP session manager & forwarder.
func NewUDPServer(cfg UDPConfig, stats *statistics.Manager, dialOut func(ctx context.Context, target string) (net.Conn, error)) *UDPServer {
	if cfg.SessionTimeout <= 0 {
		cfg.SessionTimeout = 30 * time.Second
	}
	if cfg.MaxSessions <= 0 {
		cfg.MaxSessions = 4096
	}
	if cfg.PacketLimit <= 0 {
		cfg.PacketLimit = 65535
	}
	if stats == nil {
		stats = statistics.NewManager()
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &UDPServer{
		cfg:      cfg,
		stats:    stats,
		sessions: make(map[string]*UDPSession),
		ctx:      ctx,
		cancel:   cancel,
		dialOut:  dialOut,
	}
}

// Start opens the UDP listener socket and runs packet read and reaper loops.
func (s *UDPServer) Start() error {
	laddr, err := net.ResolveUDPAddr("udp", s.cfg.ListenAddr)
	if err != nil {
		return err
	}

	conn, err := net.ListenUDP("udp", laddr)
	if err != nil {
		return fmt.Errorf("udp listen %s failed: %w", s.cfg.ListenAddr, err)
	}

	s.mu.Lock()
	s.listener = conn
	s.mu.Unlock()

	s.wg.Add(2)
	go s.readLoop()
	go s.reaperLoop()

	return nil
}

func (s *UDPServer) readLoop() {
	defer s.wg.Done()

	for {
		buf := buffer.Get()
		n, clientAddr, err := s.listener.ReadFromUDP(buf)
		if err != nil {
			buffer.Put(buf)
			select {
			case <-s.ctx.Done():
				return
			default:
				time.Sleep(10 * time.Millisecond)
				continue
			}
		}

		if n > s.cfg.PacketLimit {
			buffer.Put(buf)
			continue // drop oversized packets
		}

		s.stats.AddRxBytes(uint64(n))
		s.stats.AddRxPackets(1)

		s.handlePacket(clientAddr, buf[:n])
		buffer.Put(buf)
	}
}

func (s *UDPServer) handlePacket(clientAddr *net.UDPAddr, payload []byte) {
	key := clientAddr.String()

	s.sessionMu.RLock()
	sess, exists := s.sessions[key]
	s.sessionMu.RUnlock()

	if !exists {
		s.sessionMu.Lock()
		if len(s.sessions) >= s.cfg.MaxSessions {
			s.sessionMu.Unlock()
			return // Session limit reached, drop packet safely
		}

		// Dial outbound if dialer is provided
		var outConn net.Conn
		var err error
		if s.dialOut != nil {
			outConn, err = s.dialOut(s.ctx, "")
			if err != nil {
				s.sessionMu.Unlock()
				return
			}
		}

		sess = &UDPSession{
			Key:          key,
			ClientAddr:   clientAddr,
			OutboundConn: outConn,
			LastActive:   time.Now(),
		}
		s.sessions[key] = sess
		s.stats.IncActiveUDP()
		s.sessionMu.Unlock()

		if outConn != nil {
			s.wg.Add(1)
			go s.forwardOutboundResponses(sess)
		}
	}

	s.sessionMu.Lock()
	sess.LastActive = time.Now()
	s.sessionMu.Unlock()

	if sess.OutboundConn != nil {
		_, _ = sess.OutboundConn.Write(payload)
		s.stats.AddTxBytes(uint64(len(payload)))
		s.stats.AddTxPackets(1)
	}
}

func (s *UDPServer) forwardOutboundResponses(sess *UDPSession) {
	defer func() {
		sess.Close()
		s.removeSession(sess.Key)
		s.wg.Done()
	}()

	buf := buffer.Get()
	defer buffer.Put(buf)

	for {
		if sess.IsClosed() {
			return
		}
		_ = sess.OutboundConn.SetReadDeadline(time.Now().Add(s.cfg.SessionTimeout))
		n, err := sess.OutboundConn.Read(buf)
		if err != nil {
			return
		}

		if n > 0 {
			_, _ = s.listener.WriteToUDP(buf[:n], sess.ClientAddr)
			s.stats.AddTxBytes(uint64(n))
			s.stats.AddTxPackets(1)
		}
	}
}

func (s *UDPServer) reaperLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(s.cfg.SessionTimeout / 2)
	defer ticker.Stop()

	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			now := time.Now()
			var expired []*UDPSession

			s.sessionMu.Lock()
			for k, sess := range s.sessions {
				if now.Sub(sess.LastActive) > s.cfg.SessionTimeout {
					expired = append(expired, sess)
					delete(s.sessions, k)
				}
			}
			s.sessionMu.Unlock()

			for _, sess := range expired {
				sess.Close()
				s.stats.DecActiveUDP()
			}
		}
	}
}

func (s *UDPServer) removeSession(key string) {
	s.sessionMu.Lock()
	if _, exists := s.sessions[key]; exists {
		delete(s.sessions, key)
		s.stats.DecActiveUDP()
	}
	s.sessionMu.Unlock()
}

// Close gracefully stops the UDP server.
func (s *UDPServer) Close() error {
	s.mu.Lock()
	if s.isClosed {
		s.mu.Unlock()
		return nil
	}
	s.isClosed = true
	s.cancel()

	var err error
	if s.listener != nil {
		err = s.listener.Close()
	}
	s.mu.Unlock()

	s.sessionMu.Lock()
	for _, sess := range s.sessions {
		sess.Close()
	}
	s.sessions = make(map[string]*UDPSession)
	s.sessionMu.Unlock()

	s.wg.Wait()
	return err
}
