package vless

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"

	"github.com/shisno2/MeowSTT/pkg/profile"
	"github.com/shisno2/MeowSTT/pkg/protocol"
	"github.com/shisno2/MeowSTT/pkg/transport"
)

var (
	ErrInvalidUUID = errors.New("vless: invalid uuid length or format")
	ErrVLESSHeader = errors.New("vless: malformed vless header")
)

const (
	CommandTCP = 1
	CommandUDP = 2

	AddressTypeIPv4   = 1
	AddressTypeDomain = 2
	AddressTypeIPv6   = 3
)

// ParseUUID parses a standard 36-char string UUID (or 32-char hex) into a 16-byte slice.
func ParseUUID(s string) ([16]byte, error) {
	clean := strings.ReplaceAll(s, "-", "")
	if len(clean) != 32 {
		return [16]byte{}, ErrInvalidUUID
	}
	var out [16]byte
	b, err := hex.DecodeString(clean)
	if err != nil {
		return [16]byte{}, fmt.Errorf("%w: %v", ErrInvalidUUID, err)
	}
	copy(out[:], b)
	return out, nil
}

// BuildRequestHeader serializes standard VLESS client request header:
// [1 byte Version (0)] + [16 bytes UUID] + [1 byte Addon Len (0)] + [1 byte Command (1=TCP, 2=UDP)] + [2 bytes Port] + [1 byte AddrType] + [Address]
func BuildRequestHeader(uuid [16]byte, command byte, targetHost string, targetPort uint16) ([]byte, error) {
	buf := new(bytes.Buffer)

	// Version 0
	buf.WriteByte(0)
	// UUID 16 bytes
	buf.Write(uuid[:])
	// Addon length (0 = no addons)
	buf.WriteByte(0)
	// Command (1=TCP, 2=UDP)
	buf.WriteByte(command)

	// Port (2 bytes big endian)
	portBuf := make([]byte, 2)
	binary.BigEndian.PutUint16(portBuf, targetPort)
	buf.Write(portBuf)

	// Address encoding
	ip := net.ParseIP(targetHost)
	if ip != nil {
		if ip4 := ip.To4(); ip4 != nil {
			buf.WriteByte(AddressTypeIPv4)
			buf.Write(ip4)
		} else {
			buf.WriteByte(AddressTypeIPv6)
			buf.Write(ip.To16())
		}
	} else {
		// Domain name
		if len(targetHost) > 255 {
			return nil, errors.New("vless: domain name too long")
		}
		buf.WriteByte(AddressTypeDomain)
		buf.WriteByte(byte(len(targetHost)))
		buf.WriteString(targetHost)
	}

	return buf.Bytes(), nil
}

// VLESSSession wraps a connected server session for VLESS routing.
type VLESSSession struct {
	prof      *profile.ServerProfile
	transport transport.Transport
	uuid      [16]byte
}

// OpenStream initiates a new VLESS stream to target host and port.
func (s *VLESSSession) OpenStream(ctx context.Context, targetHost string, targetPort uint16) (transport.Stream, error) {
	dialOpts := transport.DialOptions{
		TargetNetwork: "tcp",
		TargetAddress: s.prof.HostPort(),
		TLS: &transport.TLSOptions{
			Enabled:    s.prof.TLS.Enabled,
			ServerName: s.prof.TLS.ServerName,
			Insecure:   s.prof.TLS.Insecure,
			ALPN:       s.prof.TLS.ALPN,
		},
	}

	rawStream, err := s.transport.DialStream(ctx, dialOpts)
	if err != nil {
		return nil, fmt.Errorf("vless: transport dial failed: %w", err)
	}

	header, err := BuildRequestHeader(s.uuid, CommandTCP, targetHost, targetPort)
	if err != nil {
		_ = rawStream.Close()
		return nil, err
	}

	if _, err := rawStream.Write(header); err != nil {
		_ = rawStream.Close()
		return nil, fmt.Errorf("vless: failed writing header: %w", err)
	}

	// Read VLESS response header: [1 byte Version (0)] + [1 byte Addon Len]
	respHeader := make([]byte, 2)
	if _, err := io.ReadFull(rawStream, respHeader); err != nil {
		_ = rawStream.Close()
		return nil, fmt.Errorf("vless: handshake response read error: %w", err)
	}

	if respHeader[0] != 0 {
		_ = rawStream.Close()
		return nil, fmt.Errorf("vless: unsupported server response version: %d", respHeader[0])
	}

	addonLen := int(respHeader[1])
	if addonLen > 0 {
		addonBuf := make([]byte, addonLen)
		if _, err := io.ReadFull(rawStream, addonBuf); err != nil {
			_ = rawStream.Close()
			return nil, fmt.Errorf("vless: failed to read addons: %w", err)
		}
	}

	return rawStream, nil
}

func (s *VLESSSession) OpenPacket(ctx context.Context) (transport.PacketConn, error) {
	return nil, errors.New("vless: direct packet conn not supported (use tun/tcp encapsulation)")
}

func (s *VLESSSession) Close() error {
	return nil
}

// Adapter implements protocol.Adapter for VLESS.
type Adapter struct{}

func NewAdapter() *Adapter {
	return &Adapter{}
}

func (a *Adapter) Name() string    { return "vless" }
func (a *Adapter) Version() string { return "1.0.0" }

func (a *Adapter) Capabilities() protocol.Capabilities {
	return protocol.Capabilities{
		SupportsTCP:       true,
		SupportsUDP:       true,
		SupportsTLS:       true,
		SupportsMultiplex: false,
	}
}

func (a *Adapter) Connect(ctx context.Context, prof *profile.ServerProfile, tr transport.Transport) (protocol.Session, error) {
	if prof == nil {
		return nil, errors.New("vless: nil server profile")
	}

	uuid, err := ParseUUID(prof.Credentials.UUID)
	if err != nil {
		return nil, err
	}

	return &VLESSSession{
		prof:      prof,
		transport: tr,
		uuid:      uuid,
	}, nil
}

func (a *Adapter) Close() error {
	return nil
}

func init() {
	protocol.DefaultManager.Register(NewAdapter())
}
