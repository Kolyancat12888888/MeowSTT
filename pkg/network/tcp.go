package network

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shisno2/MeowSTT/pkg/buffer"
	"github.com/shisno2/MeowSTT/pkg/statistics"
)

var (
	ErrServerClosed       = errors.New("network: server closed")
	ErrConnectionLimitHit = errors.New("network: max concurrent connections reached")
)

// TCPConfig options for TCP server
type TCPConfig struct {
	ListenAddr      string        `json:"listen_addr"`
	MaxConnections  int64         `json:"max_connections"`
	IdleTimeout     time.Duration `json:"idle_timeout"`
	KeepAlivePeriod time.Duration `json:"keep_alive_period"`
}

// TCPHandler handles accepted inbound TCP connections.
type TCPHandler func(ctx context.Context, conn net.Conn)

// TCPServer manages TCP listening, socket options, timeouts, limits, and graceful shutdown.
type TCPServer struct {
	cfg      TCPConfig
	handler  TCPHandler
	stats    *statistics.Manager
	listener net.Listener
	active   int64
	ctx      context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	mu       sync.Mutex
	isClosed bool
}

// NewTCPServer initializes a TCPServer instance.
func NewTCPServer(cfg TCPConfig, handler TCPHandler, stats *statistics.Manager) *TCPServer {
	if cfg.MaxConnections <= 0 {
		cfg.MaxConnections = 10000
	}
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = 60 * time.Second
	}
	if cfg.KeepAlivePeriod <= 0 {
		cfg.KeepAlivePeriod = 15 * time.Second
	}
	if stats == nil {
		stats = statistics.NewManager()
	}

	ctx, cancel := context.WithCancel(context.Background())
	return &TCPServer{
		cfg:     cfg,
		handler: handler,
		stats:   stats,
		ctx:     ctx,
		cancel:  cancel,
	}
}

// Start begins listening and accepting TCP connections.
func (s *TCPServer) Start() error {
	lc := net.ListenConfig{
		KeepAlive: s.cfg.KeepAlivePeriod,
	}

	ln, err := lc.Listen(s.ctx, "tcp", s.cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("tcp listen %s failed: %w", s.cfg.ListenAddr, err)
	}

	s.mu.Lock()
	s.listener = ln
	s.mu.Unlock()

	s.wg.Add(1)
	go s.acceptLoop()

	return nil
}

func (s *TCPServer) acceptLoop() {
	defer s.wg.Done()

	for {
		conn, err := s.listener.Accept()
		if err != nil {
			select {
			case <-s.ctx.Done():
				return
			default:
				time.Sleep(10 * time.Millisecond)
				continue
			}
		}

		if atomic.LoadInt64(&s.active) >= s.cfg.MaxConnections {
			_ = conn.Close()
			continue
		}

		atomic.AddInt64(&s.active, 1)
		s.stats.IncActiveTCP()

		s.wg.Add(1)
		go s.handleConnection(conn)
	}
}

func (s *TCPServer) handleConnection(conn net.Conn) {
	defer func() {
		_ = conn.Close()
		atomic.AddInt64(&s.active, -1)
		s.stats.DecActiveTCP()
		s.wg.Done()
	}()

	if tcpConn, ok := conn.(*net.TCPConn); ok {
		_ = tcpConn.SetKeepAlive(true)
		_ = tcpConn.SetKeepAlivePeriod(s.cfg.KeepAlivePeriod)
	}

	s.handler(s.ctx, conn)
}

// Close gracefully closes the listener and awaits active connection completion or ctx timeout.
func (s *TCPServer) Close() error {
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

	s.wg.Wait()
	return err
}

// RelayBiDirectional transfers data between two connections with statistics accounting and buffer pooling.
func RelayBiDirectional(ctx context.Context, c1, c2 net.Conn, stats *statistics.Manager) error {
	var wg sync.WaitGroup
	wg.Add(2)

	copyOneWay := func(dst, src net.Conn, isTx bool) {
		defer wg.Done()
		defer dst.Close()
		defer src.Close()

		buf := buffer.Get()
		defer buffer.Put(buf)

		for {
			select {
			case <-ctx.Done():
				return
			default:
			}

			nr, rErr := src.Read(buf)
			if nr > 0 {
				if stats != nil {
					if isTx {
						stats.AddTxBytes(uint64(nr))
						stats.AddTxPackets(1)
					} else {
						stats.AddRxBytes(uint64(nr))
						stats.AddRxPackets(1)
					}
				}

				nw, wErr := dst.Write(buf[:nr])
				if wErr != nil || nw != nr {
					return
				}
			}
			if rErr != nil {
				return
			}
		}
	}

	go copyOneWay(c2, c1, true)
	go copyOneWay(c1, c2, false)

	wg.Wait()
	return nil
}
