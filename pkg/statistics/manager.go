package statistics

import (
	"sync"
	"sync/atomic"
	"time"
)

// Counter tracks atomic counter values (bytes, packets).
type Counter struct {
	val uint64
}

func (c *Counter) Add(n uint64) {
	atomic.AddUint64(&c.val, n)
}

func (c *Counter) Load() uint64 {
	return atomic.LoadUint64(&c.val)
}

func (c *Counter) Reset() {
	atomic.StoreUint64(&c.val, 0)
}

// Snapshot provides an immutable point-in-time statistics view for API/monitoring.
type Snapshot struct {
	TxBytes           uint64    `json:"tx_bytes"`
	RxBytes           uint64    `json:"rx_bytes"`
	TxPackets         uint64    `json:"tx_packets"`
	RxPackets         uint64    `json:"rx_packets"`
	ActiveTCP         int64     `json:"active_tcp"`
	ActiveUDP         int64     `json:"active_udp"`
	TotalTCP          uint64    `json:"total_tcp"`
	TotalUDP          uint64    `json:"total_udp"`
	DNSQueriesTotal   uint64    `json:"dns_queries_total"`
	DNSQueriesSuccess uint64    `json:"dns_queries_success"`
	DNSQueriesFailed  uint64    `json:"dns_queries_failed"`
	UptimeSeconds     int64     `json:"uptime_seconds"`
	Timestamp         time.Time `json:"timestamp"`
}

// Manager collects and coordinates performance and traffic metrics.
type Manager struct {
	startedAt         time.Time
	txBytes           Counter
	rxBytes           Counter
	txPackets         Counter
	rxPackets         Counter
	activeTCP         int64
	activeUDP         int64
	totalTCP          Counter
	totalUDP          Counter
	dnsQueriesTotal   Counter
	dnsQueriesSuccess Counter
	dnsQueriesFailed  Counter
	mu                sync.RWMutex
}

// NewManager initializes a statistics manager.
func NewManager() *Manager {
	return &Manager{
		startedAt: time.Now(),
	}
}

func (m *Manager) AddTxBytes(n uint64)   { m.txBytes.Add(n) }
func (m *Manager) AddRxBytes(n uint64)   { m.rxBytes.Add(n) }
func (m *Manager) AddTxPackets(n uint64) { m.txPackets.Add(n) }
func (m *Manager) AddRxPackets(n uint64) { m.rxPackets.Add(n) }

func (m *Manager) IncActiveTCP() {
	atomic.AddInt64(&m.activeTCP, 1)
	m.totalTCP.Add(1)
}

func (m *Manager) DecActiveTCP() {
	atomic.AddInt64(&m.activeTCP, -1)
}

func (m *Manager) IncActiveUDP() {
	atomic.AddInt64(&m.activeUDP, 1)
	m.totalUDP.Add(1)
}

func (m *Manager) DecActiveUDP() {
	atomic.AddInt64(&m.activeUDP, -1)
}

func (m *Manager) IncDNSQuery(success bool) {
	m.dnsQueriesTotal.Add(1)
	if success {
		m.dnsQueriesSuccess.Add(1)
	} else {
		m.dnsQueriesFailed.Add(1)
	}
}

// Snapshot returns the current metrics state.
func (m *Manager) Snapshot() Snapshot {
	now := time.Now()
	return Snapshot{
		TxBytes:           m.txBytes.Load(),
		RxBytes:           m.rxBytes.Load(),
		TxPackets:         m.txPackets.Load(),
		RxPackets:         m.rxPackets.Load(),
		ActiveTCP:         atomic.LoadInt64(&m.activeTCP),
		ActiveUDP:         atomic.LoadInt64(&m.activeUDP),
		TotalTCP:          m.totalTCP.Load(),
		TotalUDP:          m.totalUDP.Load(),
		DNSQueriesTotal:   m.dnsQueriesTotal.Load(),
		DNSQueriesSuccess: m.dnsQueriesSuccess.Load(),
		DNSQueriesFailed:  m.dnsQueriesFailed.Load(),
		UptimeSeconds:     int64(now.Sub(m.startedAt).Seconds()),
		Timestamp:         now,
	}
}
