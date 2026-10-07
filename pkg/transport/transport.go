package transport

import (
	"context"
	"io"
	"net"
)

// Stream represents an abstract bidirectional streaming channel.
type Stream interface {
	io.ReadWriteCloser
	// LocalAddr returns the local network address if available.
	LocalAddr() net.Addr
	// RemoteAddr returns the remote network address if available.
	RemoteAddr() net.Addr
}

// PacketConn represents an abstract connection for datagram/packet transfer.
type PacketConn interface {
	io.Closer
	// ReadFrom reads a packet payload and source address.
	ReadFrom(p []byte) (n int, addr net.Addr, err error)
	// WriteTo writes a packet payload to destination address.
	WriteTo(p []byte, addr net.Addr) (n int, err error)
	// LocalAddr returns local bound address.
	LocalAddr() net.Addr
}

// DialOptions provides parameters for dialing outbound streams.
type DialOptions struct {
	TargetNetwork string // "tcp", "udp"
	TargetAddress string // "host:port"
}

// Transport is the core contract implemented by direct network or MeowS protocol.
type Transport interface {
	// Name identifies the transport provider (e.g., "direct", "meows").
	Name() string
	// DialStream establishes an outbound bidirectional stream.
	DialStream(ctx context.Context, opts DialOptions) (Stream, error)
	// DialPacket establishes an outbound datagram packet connection.
	DialPacket(ctx context.Context, opts DialOptions) (PacketConn, error)
	// Close cleanly terminates transport resources.
	Close() error
}
