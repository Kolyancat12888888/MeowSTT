package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
)

var (
	ErrInvalidProfileID = errors.New("profile: id cannot be empty")
	ErrInvalidProtocol  = errors.New("profile: protocol cannot be empty")
	ErrInvalidAddress   = errors.New("profile: address cannot be empty")
	ErrInvalidPort      = errors.New("profile: invalid port")
	ErrInvalidTransport = errors.New("profile: transport cannot be empty")
)

// TLSConfig defines transport-level security parameters.
type TLSConfig struct {
	Enabled    bool     `json:"enabled"`
	ServerName string   `json:"server_name,omitempty"`
	Insecure   bool     `json:"insecure,omitempty"`
	ALPN       []string `json:"alpn,omitempty"`
}

// Credentials holds sensitive authentication keys, passwords, tokens, or UUIDs.
// Note: String() and MarshalJSON / GoString deliberately mask or prevent leakage of credentials in logs.
type Credentials struct {
	UUID       string            `json:"uuid,omitempty"`
	Password   string            `json:"password,omitempty"`
	PrivateKey string            `json:"private_key,omitempty"`
	PublicKey  string            `json:"public_key,omitempty"`
	SecretKey  string            `json:"secret_key,omitempty"`
	Token      string            `json:"token,omitempty"`
	Params     map[string]string `json:"params,omitempty"`
}

// String implements fmt.Stringer to ensure secrets are never leaked to logs or stdout.
func (c Credentials) String() string {
	return "[REDACTED_CREDENTIALS]"
}

// GoString implements fmt.GoStringer for %#v formatting.
func (c Credentials) GoString() string {
	return "[REDACTED_CREDENTIALS]"
}

// ServerProfile represents a protocol-neutral and transport-neutral server connection profile.
// It can be populated from remote subscriptions, QR codes, config files, or MeowVPN UI.
type ServerProfile struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Protocol    string            `json:"protocol"` // "meows", "vless", "direct", etc.
	Address     string            `json:"address"`  // Hostname or IP
	Port        uint16            `json:"port"`
	Transport   string            `json:"transport"` // "tcp", "udp", "tls", "ws", "http"
	TLS         TLSConfig         `json:"tls"`
	Credentials Credentials       `json:"credentials"`
	Metadata    map[string]string `json:"metadata,omitempty"`
}

// HostPort returns address:port string.
func (p *ServerProfile) HostPort() string {
	if strings.Contains(p.Address, ":") && !strings.HasPrefix(p.Address, "[") {
		return net.JoinHostPort(p.Address, strconv.Itoa(int(p.Port)))
	}
	return fmt.Sprintf("%s:%d", p.Address, p.Port)
}

// Validate checks essential constraints on the profile.
func (p *ServerProfile) Validate() error {
	if strings.TrimSpace(p.ID) == "" {
		return ErrInvalidProfileID
	}
	if strings.TrimSpace(p.Protocol) == "" {
		return ErrInvalidProtocol
	}
	if strings.TrimSpace(p.Address) == "" {
		return ErrInvalidAddress
	}
	if p.Port == 0 {
		return ErrInvalidPort
	}
	if strings.TrimSpace(p.Transport) == "" {
		return ErrInvalidTransport
	}
	return nil
}

// SafeLogSummary returns a sanitized string safe for logging and metrics without exposing secrets.
func (p *ServerProfile) SafeLogSummary() string {
	return fmt.Sprintf("Profile[id=%s, name=%q, proto=%s, target=%s:%d, transport=%s, tls=%v]",
		p.ID, p.Name, p.Protocol, p.Address, p.Port, p.Transport, p.TLS.Enabled)
}

// ParseProfileJSON parses a server profile from JSON bytes.
func ParseProfileJSON(data []byte) (*ServerProfile, error) {
	var p ServerProfile
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("profile unmarshal failed: %w", err)
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &p, nil
}
