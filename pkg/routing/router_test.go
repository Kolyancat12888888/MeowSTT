package routing

import (
	"testing"
)

func TestRouterMatching(t *testing.T) {
	router := NewRouter(ActionProxy)

	// Block ad domain
	err := router.ParseAndAddRule("block-ads", ActionBlock, nil, []string{".doubleclick.net", "ads.example.com"}, nil, ProtoAny)
	if err != nil {
		t.Fatalf("ParseAndAddRule failed: %v", err)
	}

	// Direct LAN
	err = router.ParseAndAddRule("lan", ActionDirect, []string{"192.168.0.0/16", "10.0.0.0/8", "127.0.0.1"}, nil, nil, ProtoAny)
	if err != nil {
		t.Fatalf("ParseAndAddRule failed: %v", err)
	}

	// Port 53 DNS direct
	err = router.ParseAndAddRule("dns-direct", ActionDirect, nil, nil, []string{"53"}, ProtoUDP)
	if err != nil {
		t.Fatalf("ParseAndAddRule failed: %v", err)
	}

	cases := []struct {
		target Target
		expect Action
	}{
		{Target{Network: "tcp", Host: "pagead2.doubleclick.net", Port: 443}, ActionBlock},
		{Target{Network: "tcp", Host: "ads.example.com", Port: 80}, ActionBlock},
		{Target{Network: "tcp", Host: "192.168.1.50", Port: 8080}, ActionDirect},
		{Target{Network: "udp", Host: "1.1.1.1", Port: 53, Protocol: ProtoUDP}, ActionDirect},
		{Target{Network: "tcp", Host: "github.com", Port: 443}, ActionProxy},
	}

	for _, c := range cases {
		act, name := router.Match(c.target)
		if act != c.expect {
			t.Errorf("Target %s matched %s (%s), expected %s", c.target, act, name, c.expect)
		}
	}
}
