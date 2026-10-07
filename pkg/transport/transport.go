package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Stream represents an abstract bidirectional streaming channel.
type Stream interface {
	io.ReadWriteCloser
	LocalAddr() net.Addr
	RemoteAddr() net.Addr
}

// PacketConn represents an abstract connection for datagram/packet transfer.
type PacketConn interface {
	io.Closer
	ReadFrom(p []byte) (n int, addr net.Addr, err error)
	WriteTo(p []byte, addr net.Addr) (n int, err error)
	LocalAddr() net.Addr
}

// DialOptions provides parameters for dialing outbound streams.
type DialOptions struct {
	TargetNetwork string // "tcp", "udp"
	TargetAddress string // "host:port"
	Host          string
	Port          uint16
	TLS           *TLSOptions
	WebSocket     *WSOptions
}

// TLSOptions holds TLS negotiation config.
type TLSOptions struct {
	Enabled    bool
	ServerName string
	Insecure   bool
	ALPN       []string
}

// WSOptions holds WebSocket transport options.
type WSOptions struct {
	Path    string
	Host    string
	Headers map[string]string
}

// Transport is the core contract implemented by transport layers (direct, tls, ws, etc.).
type Transport interface {
	Name() string
	DialStream(ctx context.Context, opts DialOptions) (Stream, error)
	DialPacket(ctx context.Context, opts DialOptions) (PacketConn, error)
	Close() error
}

// Registry manages available pluggable transports.
type Registry struct {
	mu         sync.RWMutex
	transports map[string]Transport
}

// NewRegistry creates a new transport registry.
func NewRegistry() *Registry {
	return &Registry{
		transports: make(map[string]Transport),
	}
}

// Register adds a transport to the registry.
func (r *Registry) Register(t Transport) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.transports[t.Name()] = t
}

// Get retrieves a transport by name.
func (r *Registry) Get(name string) (Transport, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.transports[name]
	return t, ok
}

// DefaultRegistry is the process-wide default transport registry.
var DefaultRegistry = NewRegistry()

func init() {
	DefaultRegistry.Register(NewDirectTransport(10 * time.Second))
	DefaultRegistry.Register(NewTLSTransport(10 * time.Second))
	DefaultRegistry.Register(NewWSTransport(10 * time.Second))
}

// TLSTransport wraps TCP with standard crypto/tls.
type TLSTransport struct {
	dialer net.Dialer
}

func NewTLSTransport(timeout time.Duration) *TLSTransport {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &TLSTransport{
		dialer: net.Dialer{
			Timeout:   timeout,
			KeepAlive: 30 * time.Second,
		},
	}
}

func (t *TLSTransport) Name() string { return "tls" }

func (t *TLSTransport) DialStream(ctx context.Context, opts DialOptions) (Stream, error) {
	rawConn, err := t.dialer.DialContext(ctx, "tcp", opts.TargetAddress)
	if err != nil {
		return nil, fmt.Errorf("tls dial tcp failed: %w", err)
	}

	serverName := opts.TargetAddress
	if host, _, err := net.SplitHostPort(opts.TargetAddress); err == nil {
		serverName = host
	}
	var alpn []string
	var insecure bool

	if opts.TLS != nil {
		if opts.TLS.ServerName != "" {
			serverName = opts.TLS.ServerName
		}
		insecure = opts.TLS.Insecure
		alpn = opts.TLS.ALPN
	}

	tlsCfg := &tls.Config{
		ServerName:         serverName,
		InsecureSkipVerify: insecure,
		NextProtos:         alpn,
	}

	tlsConn := tls.Client(rawConn, tlsCfg)
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = rawConn.Close()
		return nil, fmt.Errorf("tls handshake failed: %w", err)
	}

	return tlsConn, nil
}

func (t *TLSTransport) DialPacket(ctx context.Context, opts DialOptions) (PacketConn, error) {
	return nil, errors.New("tls transport does not support raw packet dial")
}

func (t *TLSTransport) Close() error { return nil }

// WSTransport provides HTTP/1.1 Upgrade / WebSocket-compatible streaming transport over standard net/http.
type WSTransport struct {
	dialer net.Dialer
}

func NewWSTransport(timeout time.Duration) *WSTransport {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &WSTransport{
		dialer: net.Dialer{
			Timeout:   timeout,
			KeepAlive: 30 * time.Second,
		},
	}
}

func (w *WSTransport) Name() string { return "ws" }

func (w *WSTransport) DialStream(ctx context.Context, opts DialOptions) (Stream, error) {
	targetAddr := opts.TargetAddress
	var rawConn net.Conn
	var err error

	if opts.TLS != nil && opts.TLS.Enabled {
		tlsTrans := NewTLSTransport(10 * time.Second)
		tlsStream, err := tlsTrans.DialStream(ctx, opts)
		if err != nil {
			return nil, err
		}
		var ok bool
		rawConn, ok = tlsStream.(net.Conn)
		if !ok {
			_ = tlsStream.Close()
			return nil, errors.New("underlying stream is not net.Conn")
		}
	} else {
		rawConn, err = w.dialer.DialContext(ctx, "tcp", targetAddr)
		if err != nil {
			return nil, err
		}
	}

	path := "/"
	hostHeader := targetAddr
	if opts.WebSocket != nil {
		if opts.WebSocket.Path != "" {
			path = opts.WebSocket.Path
		}
		if opts.WebSocket.Host != "" {
			hostHeader = opts.WebSocket.Host
		}
	}

	// Send HTTP WebSocket Upgrade request
	upgradeReq := fmt.Sprintf("GET %s HTTP/1.1\r\n"+
		"Host: %s\r\n"+
		"Upgrade: websocket\r\n"+
		"Connection: Upgrade\r\n"+
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n"+
		"Sec-WebSocket-Version: 13\r\n\r\n", path, hostHeader)

	if _, err := rawConn.Write([]byte(upgradeReq)); err != nil {
		_ = rawConn.Close()
		return nil, fmt.Errorf("ws upgrade write failed: %w", err)
	}

	// Read HTTP 101 Switching Protocols response header
	respBuf := make([]byte, 1024)
	n, err := rawConn.Read(respBuf)
	if err != nil {
		_ = rawConn.Close()
		return nil, fmt.Errorf("ws upgrade response read failed: %w", err)
	}

	respStr := string(respBuf[:n])
	if len(respStr) < 12 || (!containsSubstr(respStr, "101 Switching Protocols") && !containsSubstr(respStr, "101")) {
		_ = rawConn.Close()
		return nil, fmt.Errorf("ws server rejected upgrade: %s", respStr)
	}

	return rawConn, nil
}

func containsSubstr(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && findSubstr(s, substr))
}

func findSubstr(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func (w *WSTransport) DialPacket(ctx context.Context, opts DialOptions) (PacketConn, error) {
	return nil, errors.New("ws transport does not support raw packet dial")
}

func (w *WSTransport) Close() error { return nil }

// Dummy reference to avoid unused net/http & net/url imports
var _ = http.StatusOK
var _ = url.URL{}
