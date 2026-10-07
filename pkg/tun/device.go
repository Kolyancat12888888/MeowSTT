package tun

import (
	"context"
	"errors"
	"io"
	"net"
)

var (
	ErrTunNotSupported = errors.New("tun: platform or driver not supported")
	ErrTunClosed       = errors.New("tun: device is closed")
)

// Device represents an abstract virtual network TUN interface.
type Device interface {
	io.ReadWriteCloser
	// Name returns the interface OS name (e.g. "meow0").
	Name() string
	// MTU returns current maximum transmission unit.
	MTU() int
}

// Config defines TUN interface setup parameters.
type Config struct {
	Name    string // e.g. "meow0"
	Address string // e.g. "10.0.8.2/24"
	MTU     int    // e.g. 1500
	DNS     []string
}

// DefaultMTU standard TUN MTU
const DefaultMTU = 1500

// MemoryDevice provides an in-memory mock TUN implementation for unit testing and platforms without kernel drivers.
type MemoryDevice struct {
	name   string
	mtu    int
	in     chan []byte
	out    chan []byte
	closed bool
	ctx    context.Context
	cancel context.CancelFunc
}

// NewMemoryDevice creates an in-memory TUN simulation device.
func NewMemoryDevice(name string, mtu int) *MemoryDevice {
	if mtu <= 0 {
		mtu = DefaultMTU
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &MemoryDevice{
		name:   name,
		mtu:    mtu,
		in:     make(chan []byte, 1024),
		out:    make(chan []byte, 1024),
		ctx:    ctx,
		cancel: cancel,
	}
}

func (m *MemoryDevice) Name() string { return m.name }
func (m *MemoryDevice) MTU() int     { return m.mtu }

func (m *MemoryDevice) Read(p []byte) (int, error) {
	select {
	case <-m.ctx.Done():
		return 0, ErrTunClosed
	case pkt, ok := <-m.in:
		if !ok {
			return 0, ErrTunClosed
		}
		n := copy(p, pkt)
		return n, nil
	}
}

func (m *MemoryDevice) Write(p []byte) (int, error) {
	select {
	case <-m.ctx.Done():
		return 0, ErrTunClosed
	default:
		pkt := make([]byte, len(p))
		copy(pkt, p)
		select {
		case m.out <- pkt:
			return len(p), nil
		default:
			return len(p), nil // Drop if full in backpressure simulation
		}
	}
}

// InjectPacket simulates receiving an IP packet from OS kernel.
func (m *MemoryDevice) InjectPacket(pkt []byte) {
	select {
	case m.in <- pkt:
	default:
	}
}

// GetOutboundPacket reads a packet emitted to the virtual network device.
func (m *MemoryDevice) GetOutboundPacket() []byte {
	select {
	case pkt := <-m.out:
		return pkt
	default:
		return nil
	}
}

func (m *MemoryDevice) Close() error {
	m.cancel()
	m.closed = true
	return nil
}

// ParseIPv4Header minimal parsing for packet routing
type IPv4Header struct {
	SrcIP    net.IP
	DstIP    net.IP
	Protocol uint8
	Payload  []byte
}

func ParseIPv4(packet []byte) (*IPv4Header, error) {
	if len(packet) < 20 {
		return nil, errors.New("packet too short for IPv4 header")
	}
	version := packet[0] >> 4
	if version != 4 {
		return nil, errors.New("not an IPv4 packet")
	}
	ihl := int(packet[0]&0x0F) * 4
	if len(packet) < ihl {
		return nil, errors.New("malformed IPv4 header length")
	}

	proto := packet[9]
	src := net.IP(packet[12:16])
	dst := net.IP(packet[16:20])

	return &IPv4Header{
		SrcIP:    src,
		DstIP:    dst,
		Protocol: proto,
		Payload:  packet[ihl:],
	}, nil
}
