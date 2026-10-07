package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// Config represents complete MeowSTT configuration.
type Config struct {
	Core     CoreConfig    `json:"core"`
	Inbounds InboundConfig `json:"inbounds"`
	DNS      DNSConfig     `json:"dns"`
	Routing  RoutingConfig `json:"routing"`
	TUN      TUNConfig     `json:"tun"`
	API      APIConfig     `json:"api"`
	Logging  LoggingConfig `json:"logging"`
}

type CoreConfig struct {
	MaxOpenConnections int `json:"max_open_connections"`
	BufferSizeKB       int `json:"buffer_size_kb"`
}

type InboundConfig struct {
	TCPAddr        string `json:"tcp_addr"`
	UDPAddr        string `json:"udp_addr"`
	IdleTimeoutSec int    `json:"idle_timeout_sec"`
}

type DNSConfig struct {
	Upstreams   []string `json:"upstreams"`
	TimeoutSec  int      `json:"timeout_sec"`
	CacheTTLSec int      `json:"cache_ttl_sec"`
}

type RuleConfig struct {
	Name     string   `json:"name"`
	Action   string   `json:"action"` // direct, proxy, block
	CIDRs    []string `json:"cidrs,omitempty"`
	Domains  []string `json:"domains,omitempty"`
	Ports    []string `json:"ports,omitempty"`
	Protocol string   `json:"protocol,omitempty"` // tcp, udp, any
}

type RoutingConfig struct {
	DefaultAction string       `json:"default_action"`
	Rules         []RuleConfig `json:"rules"`
}

type TUNConfig struct {
	Enabled bool   `json:"enabled"`
	Name    string `json:"name"`
	Address string `json:"address"`
	MTU     int    `json:"mtu"`
}

type APIConfig struct {
	ListenAddr string `json:"listen_addr"`
	AuthToken  string `json:"auth_token,omitempty"`
}

type LoggingConfig struct {
	Level string `json:"level"` // debug, info, warn, error
}

// DefaultConfig provides recommended production defaults.
func DefaultConfig() *Config {
	return &Config{
		Core: CoreConfig{
			MaxOpenConnections: 10000,
			BufferSizeKB:       16,
		},
		Inbounds: InboundConfig{
			TCPAddr:        "127.0.0.1:1080",
			UDPAddr:        "127.0.0.1:1080",
			IdleTimeoutSec: 60,
		},
		DNS: DNSConfig{
			Upstreams:   []string{"1.1.1.1:53", "8.8.8.8:53"},
			TimeoutSec:  3,
			CacheTTLSec: 300,
		},
		Routing: RoutingConfig{
			DefaultAction: "proxy",
			Rules: []RuleConfig{
				{
					Name:   "direct-private-networks",
					Action: "direct",
					CIDRs:  []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"},
				},
			},
		},
		TUN: TUNConfig{
			Enabled: false,
			Name:    "meow0",
			Address: "10.0.8.2/24",
			MTU:     1500,
		},
		API: APIConfig{
			ListenAddr: "127.0.0.1:9090",
		},
		Logging: LoggingConfig{
			Level: "info",
		},
	}
}

// Validate validates configuration sanity.
func (c *Config) Validate() error {
	if c.Core.MaxOpenConnections <= 0 {
		return errors.New("core.max_open_connections must be > 0")
	}
	if c.Inbounds.TCPAddr == "" && c.Inbounds.UDPAddr == "" && !c.TUN.Enabled {
		return errors.New("at least one inbound or TUN must be enabled")
	}
	if len(c.DNS.Upstreams) == 0 {
		return errors.New("dns.upstreams cannot be empty")
	}
	return nil
}

// LoadFromFile parses JSON configuration from disk.
func LoadFromFile(filePath string) (*Config, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("reading config file %s: %w", filePath, err)
	}
	cfg := DefaultConfig()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("unmarshaling config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}
	return cfg, nil
}
