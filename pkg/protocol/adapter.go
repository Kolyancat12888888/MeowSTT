package protocol

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"

	"github.com/shisno2/MeowSTT/pkg/profile"
	"github.com/shisno2/MeowSTT/pkg/transport"
)

var (
	ErrProtocolNotSupported = errors.New("protocol: adapter not registered")
	ErrProtocolClosed       = errors.New("protocol: adapter is closed")
)

// Capabilities represents the feature set of a protocol adapter.
type Capabilities struct {
	SupportsTCP       bool `json:"supports_tcp"`
	SupportsUDP       bool `json:"supports_udp"`
	SupportsTLS       bool `json:"supports_tls"`
	SupportsMultiplex bool `json:"supports_multiplex"`
}

// Adapter is the common interface implemented by all protocol engines (MeowS, VLESS, etc.).
type Adapter interface {
	// Name returns unique protocol name identifier ("meows", "vless", "direct").
	Name() string
	// Version returns the protocol implementation version.
	Version() string
	// Capabilities returns supported operations.
	Capabilities() Capabilities
	// Connect initializes protocol-specific handshake over underlying transport stream.
	Connect(ctx context.Context, prof *profile.ServerProfile, tr transport.Transport) (Session, error)
	// Close releases any global adapter resources.
	Close() error
}

// Session represents an established authenticated session to a server endpoint.
type Session interface {
	// OpenStream opens an outbound stream to the target host and port.
	OpenStream(ctx context.Context, targetHost string, targetPort uint16) (transport.Stream, error)
	// OpenPacket opens or sends datagrams if supported by the protocol.
	OpenPacket(ctx context.Context) (transport.PacketConn, error)
	// Close cleanly terminates the session.
	Close() error
}

// Manager coordinates registered protocol adapters and manages connection profiles.
type Manager struct {
	mu       sync.RWMutex
	adapters map[string]Adapter
}

// NewManager creates a protocol manager.
func NewManager() *Manager {
	return &Manager{
		adapters: make(map[string]Adapter),
	}
}

// Register registers an adapter by name.
func (m *Manager) Register(a Adapter) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.adapters[a.Name()] = a
}

// Get retrieves an adapter by name.
func (m *Manager) Get(name string) (Adapter, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.adapters[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrProtocolNotSupported, name)
	}
	return a, nil
}

// ListAdapters returns all registered adapter names.
func (m *Manager) ListAdapters() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	list := make([]string, 0, len(m.adapters))
	for name := range m.adapters {
		list = append(list, name)
	}
	return list
}

// DirectSession implements Session for direct, unencapsulated OS networking.
type DirectSession struct {
	tr transport.Transport
}

func (s *DirectSession) OpenStream(ctx context.Context, targetHost string, targetPort uint16) (transport.Stream, error) {
	return s.tr.DialStream(ctx, transport.DialOptions{
		TargetNetwork: "tcp",
		TargetAddress: fmt.Sprintf("%s:%d", targetHost, targetPort),
	})
}

func (s *DirectSession) OpenPacket(ctx context.Context) (transport.PacketConn, error) {
	return s.tr.DialPacket(ctx, transport.DialOptions{
		TargetNetwork: "udp",
	})
}

func (s *DirectSession) Close() error { return nil }

// DirectAdapter implements Adapter for direct connections.
type DirectAdapter struct{}

func NewDirectAdapter() *DirectAdapter   { return &DirectAdapter{} }
func (d *DirectAdapter) Name() string    { return "direct" }
func (d *DirectAdapter) Version() string { return "1.0.0" }
func (d *DirectAdapter) Capabilities() Capabilities {
	return Capabilities{SupportsTCP: true, SupportsUDP: true, SupportsTLS: false, SupportsMultiplex: false}
}
func (d *DirectAdapter) Connect(ctx context.Context, prof *profile.ServerProfile, tr transport.Transport) (Session, error) {
	return &DirectSession{tr: tr}, nil
}
func (d *DirectAdapter) Close() error { return nil }

// DefaultManager process-wide singleton with default adapters registered.
var DefaultManager = NewManager()

func init() {
	DefaultManager.Register(NewDirectAdapter())
}

// Dummy check
var _ io.Closer = (*DirectSession)(nil)
var _ net.Addr
