package routing

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
)

// Action dictates the routing destination/behavior.
type Action string

const (
	ActionDirect Action = "direct"
	ActionProxy  Action = "proxy"
	ActionBlock  Action = "block"
)

// Protocol identifies traffic layer 4 protocol.
type Protocol string

const (
	ProtoTCP Protocol = "tcp"
	ProtoUDP Protocol = "udp"
	ProtoAny Protocol = "any"
)

// Target describes an outbound network connection / packet request.
type Target struct {
	Network  string // "tcp", "udp"
	Host     string // IP string or domain name
	Port     uint16 // destination port
	Protocol Protocol
}

func (t Target) String() string {
	return fmt.Sprintf("%s:%s:%d", t.Network, t.Host, t.Port)
}

// Rule defines matching criteria for a packet or connection.
type Rule struct {
	Name     string
	Action   Action
	IPs      []*net.IPNet
	Domains  []string // exact match or suffix match if starts with "."
	Ports    []uint16
	Protocol Protocol
}

// Router executes fast deterministic rule evaluation for routing traffic.
type Router struct {
	mu            sync.RWMutex
	rules         []Rule
	defaultAction Action
}

// NewRouter constructs a Router with a fallback action.
func NewRouter(defaultAction Action) *Router {
	if defaultAction == "" {
		defaultAction = ActionProxy
	}
	return &Router{
		rules:         make([]Rule, 0),
		defaultAction: defaultAction,
	}
}

// AddRule adds an evaluated rule in order of priority.
func (r *Router) AddRule(rule Rule) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rules = append(r.rules, rule)
}

// ParseAndAddRule parses config strings into a rule.
func (r *Router) ParseAndAddRule(name string, action Action, cidrs []string, domains []string, ports []string, proto Protocol) error {
	var ipNets []*net.IPNet
	for _, cidrStr := range cidrs {
		cidrStr = strings.TrimSpace(cidrStr)
		if cidrStr == "" {
			continue
		}
		if !strings.Contains(cidrStr, "/") {
			// Single IP -> /32 or /128
			ip := net.ParseIP(cidrStr)
			if ip == nil {
				return fmt.Errorf("invalid IP: %s", cidrStr)
			}
			if ip.To4() != nil {
				cidrStr += "/32"
			} else {
				cidrStr += "/128"
			}
		}
		_, ipNet, err := net.ParseCIDR(cidrStr)
		if err != nil {
			return fmt.Errorf("invalid CIDR %s: %w", cidrStr, err)
		}
		ipNets = append(ipNets, ipNet)
	}

	var parsedPorts []uint16
	for _, pStr := range ports {
		pStr = strings.TrimSpace(pStr)
		if pStr == "" {
			continue
		}
		p, err := strconv.ParseUint(pStr, 10, 16)
		if err != nil {
			return fmt.Errorf("invalid port %s: %w", pStr, err)
		}
		parsedPorts = append(parsedPorts, uint16(p))
	}

	cleanDomains := make([]string, 0, len(domains))
	for _, d := range domains {
		d = strings.TrimSpace(strings.ToLower(d))
		if d != "" {
			cleanDomains = append(cleanDomains, d)
		}
	}

	if proto == "" {
		proto = ProtoAny
	}

	r.AddRule(Rule{
		Name:     name,
		Action:   action,
		IPs:      ipNets,
		Domains:  cleanDomains,
		Ports:    parsedPorts,
		Protocol: proto,
	})
	return nil
}

// Match evaluates rules against the target and returns the selected action.
func (r *Router) Match(t Target) (Action, string) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	parsedIP := net.ParseIP(t.Host)
	targetHostLower := strings.ToLower(t.Host)

	for _, rule := range r.rules {
		// Protocol check
		if rule.Protocol != ProtoAny && rule.Protocol != "" {
			if rule.Protocol != t.Protocol && string(rule.Protocol) != t.Network {
				continue
			}
		}

		hasPorts := len(rule.Ports) > 0
		hasDomains := len(rule.Domains) > 0
		hasIPs := len(rule.IPs) > 0

		// If no specific criteria specified, protocol check alone might match
		if !hasPorts && !hasDomains && !hasIPs {
			if rule.Protocol != ProtoAny && rule.Protocol != "" {
				return rule.Action, rule.Name
			}
			continue
		}

		// Port check
		if hasPorts {
			portMatched := false
			for _, p := range rule.Ports {
				if p == t.Port {
					portMatched = true
					break
				}
			}
			if !portMatched {
				continue
			}
			// If rule ONLY has ports (and matched), return action
			if !hasDomains && !hasIPs {
				return rule.Action, rule.Name
			}
		}

		// Domain check
		if hasDomains {
			domainMatched := false
			for _, d := range rule.Domains {
				if strings.HasPrefix(d, ".") {
					if strings.HasSuffix(targetHostLower, d) || targetHostLower == strings.TrimPrefix(d, ".") {
						domainMatched = true
						break
					}
				} else if targetHostLower == d {
					domainMatched = true
					break
				}
			}
			if domainMatched {
				return rule.Action, rule.Name
			}
		}

		// IP / CIDR check
		if hasIPs && parsedIP != nil {
			for _, ipNet := range rule.IPs {
				if ipNet.Contains(parsedIP) {
					return rule.Action, rule.Name
				}
			}
		}
	}

	return r.defaultAction, "default"
}

// Reset clears all configured rules.
func (r *Router) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rules = r.rules[:0]
}
