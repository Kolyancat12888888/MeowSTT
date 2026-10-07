package dns

import (
	"context"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

func TestDNSResolveMalformed(t *testing.T) {
	srv := NewServer(Config{})
	_, err := srv.Resolve(context.Background(), []byte{0x00, 0x01})
	if err == nil {
		t.Fatalf("expected error on malformed DNS packet, got nil")
	}
}

func TestDNSCache(t *testing.T) {
	srv := NewServer(Config{
		Timeout:  100 * time.Millisecond,
		CacheTTL: 10 * time.Second,
	})

	// Pre-populate cache manually
	name, _ := dnsmessage.NewName("example.com.")
	q := dnsmessage.Question{
		Name:  name,
		Type:  dnsmessage.TypeA,
		Class: dnsmessage.ClassINET,
	}
	key := cacheKey(q)

	dummyResp := []byte{0x12, 0x34, 0x81, 0x80, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x00, 0x00}
	srv.cache[key] = CacheEntry{
		Response:  dummyResp,
		ExpiresAt: time.Now().Add(10 * time.Second),
	}

	// Build query for example.com
	builder := dnsmessage.NewBuilder(nil, dnsmessage.Header{ID: 0xABCD})
	_ = builder.StartQuestions()
	_ = builder.Question(q)
	queryBytes, _ := builder.Finish()

	resp, err := srv.Resolve(context.Background(), queryBytes)
	if err != nil {
		t.Fatalf("Resolve from cache failed: %v", err)
	}

	if len(resp) < 2 || resp[0] != 0xAB || resp[1] != 0xCD {
		t.Fatalf("Expected cached response to have ID 0xABCD, got %x %x", resp[0], resp[1])
	}
}
