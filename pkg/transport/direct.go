package transport

import (
	"context"
	"net"
	"time"
)

// DirectTransport implements standard OS-level networking dialer.
type DirectTransport struct {
	dialer net.Dialer
}

// NewDirectTransport creates a direct outbound transport.
func NewDirectTransport(timeout time.Duration) *DirectTransport {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	return &DirectTransport{
		dialer: net.Dialer{
			Timeout:   timeout,
			KeepAlive: 30 * time.Second,
		},
	}
}

func (d *DirectTransport) Name() string {
	return "direct"
}

func (d *DirectTransport) DialStream(ctx context.Context, opts DialOptions) (Stream, error) {
	conn, err := d.dialer.DialContext(ctx, opts.TargetNetwork, opts.TargetAddress)
	if err != nil {
		return nil, err
	}
	return conn, nil
}

func (d *DirectTransport) DialPacket(ctx context.Context, opts DialOptions) (PacketConn, error) {
	var lc net.ListenConfig
	pConn, err := lc.ListenPacket(ctx, opts.TargetNetwork, ":0")
	if err != nil {
		return nil, err
	}
	return pConn, nil
}

func (d *DirectTransport) Close() error {
	return nil
}
