package dns

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

var (
	ErrDNSQueryFailed = errors.New("dns: query failed on all upstreams")
	ErrDNSMalformed   = errors.New("dns: malformed DNS packet")
)

// CacheEntry holds cached DNS response payload and expiry time.
type CacheEntry struct {
	Response  []byte
	ExpiresAt time.Time
}

// Server handles DNS resolution with UDP/TCP support and caching.
type Server struct {
	upstreams []string      // e.g. ["1.1.1.1:53", "8.8.8.8:53"]
	timeout   time.Duration // query timeout
	cacheTTL  time.Duration // minimum cache duration
	cache     map[string]CacheEntry
	cacheMu   sync.RWMutex
	tcpClient *net.Dialer
}

// Config DNS server options
type Config struct {
	Upstreams []string
	Timeout   time.Duration
	CacheTTL  time.Duration
}

// NewServer constructs a new DNS resolver.
func NewServer(cfg Config) *Server {
	if len(cfg.Upstreams) == 0 {
		cfg.Upstreams = []string{"1.1.1.1:53", "8.8.8.8:53"}
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 3 * time.Second
	}
	if cfg.CacheTTL <= 0 {
		cfg.CacheTTL = 60 * time.Second
	}

	return &Server{
		upstreams: cfg.Upstreams,
		timeout:   cfg.Timeout,
		cacheTTL:  cfg.CacheTTL,
		cache:     make(map[string]CacheEntry),
		tcpClient: &net.Dialer{Timeout: cfg.Timeout},
	}
}

func cacheKey(q dnsmessage.Question) string {
	return fmt.Sprintf("%s:%d:%d", q.Name.String(), q.Type, q.Class)
}

// Resolve processes an incoming DNS query (UDP wire format) and returns response.
func (s *Server) Resolve(ctx context.Context, queryBytes []byte) ([]byte, error) {
	var p dnsmessage.Parser
	hdr, err := p.Start(queryBytes)
	if err != nil {
		return nil, ErrDNSMalformed
	}

	q, err := p.Question()
	if err != nil {
		return nil, ErrDNSMalformed
	}

	key := cacheKey(q)

	// Check cache
	s.cacheMu.RLock()
	entry, found := s.cache[key]
	s.cacheMu.RUnlock()

	if found && time.Now().Before(entry.ExpiresAt) {
		// Clone response and replace transaction ID with current query ID
		resp := make([]byte, len(entry.Response))
		copy(resp, entry.Response)
		if len(resp) >= 2 {
			resp[0] = byte(hdr.ID >> 8)
			resp[1] = byte(hdr.ID & 0xFF)
		}
		return resp, nil
	}

	// Query upstreams with fallback
	var lastErr error
	for _, upstream := range s.upstreams {
		resp, qErr := s.queryUpstream(ctx, upstream, queryBytes)
		if qErr == nil && len(resp) > 0 {
			// Cache positive response
			s.cacheMu.Lock()
			s.cache[key] = CacheEntry{
				Response:  resp,
				ExpiresAt: time.Now().Add(s.cacheTTL),
			}
			s.cacheMu.Unlock()
			return resp, nil
		}
		lastErr = qErr
	}

	if lastErr != nil {
		return nil, fmt.Errorf("%w: %v", ErrDNSQueryFailed, lastErr)
	}
	return nil, ErrDNSQueryFailed
}

func (s *Server) queryUpstream(ctx context.Context, upstream string, query []byte) ([]byte, error) {
	// UDP upstream query
	conn, err := net.DialTimeout("udp", upstream, s.timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	deadline := time.Now().Add(s.timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)

	if _, err = conn.Write(query); err != nil {
		return nil, err
	}

	buf := make([]byte, 2048)
	n, err := conn.Read(buf)
	if err != nil {
		// Try TCP fallback if UDP fails or truncates
		return s.queryUpstreamTCP(ctx, upstream, query)
	}

	return buf[:n], nil
}

func (s *Server) queryUpstreamTCP(ctx context.Context, upstream string, query []byte) ([]byte, error) {
	conn, err := s.tcpClient.DialContext(ctx, "tcp", upstream)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	_ = conn.SetDeadline(time.Now().Add(s.timeout))

	// TCP DNS prefixes query with 2-byte length
	req := make([]byte, 2+len(query))
	req[0] = byte(len(query) >> 8)
	req[1] = byte(len(query) & 0xFF)
	copy(req[2:], query)

	if _, err = conn.Write(req); err != nil {
		return nil, err
	}

	lenBuf := make([]byte, 2)
	if _, err = conn.Read(lenBuf); err != nil {
		return nil, err
	}
	respLen := int(lenBuf[0])<<8 | int(lenBuf[1])
	if respLen <= 0 || respLen > 65535 {
		return nil, ErrDNSMalformed
	}

	resp := make([]byte, respLen)
	var readTotal int
	for readTotal < respLen {
		nr, rErr := conn.Read(resp[readTotal:])
		if rErr != nil {
			return nil, rErr
		}
		readTotal += nr
	}
	return resp, nil
}

// ClearCache flushes cached DNS records.
func (s *Server) ClearCache() {
	s.cacheMu.Lock()
	defer s.cacheMu.Unlock()
	s.cache = make(map[string]CacheEntry)
}
