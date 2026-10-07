package platform

import (
	"context"
	"net"
	"runtime"
	"syscall"

	"github.com/shisno2/MeowSTT/pkg/tun"
)

// Platform provides OS-agnostic network and system abstraction.
type Platform interface {
	// OS returns runtime GOOS name.
	OS() string
	// CreateTUN creates platform-appropriate TUN device or MemoryDevice fallback.
	CreateTUN(cfg tun.Config) (tun.Device, error)
	// ProtectSocket protects socket fd on mobile platforms (Android VpnService.protect).
	// On Windows and Linux, this is a no-op returning nil.
	ProtectSocket(fd uintptr) error
}

type defaultPlatform struct{}

// NewPlatform initializes platform abstraction instance.
func NewPlatform() Platform {
	return &defaultPlatform{}
}

func (p *defaultPlatform) OS() string {
	return runtime.GOOS
}

func (p *defaultPlatform) CreateTUN(cfg tun.Config) (tun.Device, error) {
	// MemoryDevice provides pure Go cross-platform emulation (Windows/Linux/Android-ready)
	return tun.NewMemoryDevice(cfg.Name, cfg.MTU), nil
}

func (p *defaultPlatform) ProtectSocket(fd uintptr) error {
	// On Windows and Linux, socket protection is not needed.
	// On future Android, this hook delegates to Java/JNI VpnService.protect(fd).
	return nil
}

// DialContext creates a network connection honoring platform socket protection hooks.
func DialContext(ctx context.Context, p Platform, network, address string) (net.Conn, error) {
	var dialer net.Dialer
	dialer.Control = func(network, address string, c syscall.RawConn) error {
		var controlErr error
		err := c.Control(func(fd uintptr) {
			if p != nil {
				controlErr = p.ProtectSocket(fd)
			}
		})
		if err != nil {
			return err
		}
		return controlErr
	}
	return dialer.DialContext(ctx, network, address)
}
