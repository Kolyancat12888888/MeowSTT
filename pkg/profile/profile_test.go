package profile

import (
	"strings"
	"testing"
)

func TestProfileRedaction(t *testing.T) {
	prof := ServerProfile{
		ID:        "prof-1",
		Name:      "Fast Meow Node",
		Protocol:  "vless",
		Address:   "node1.example.com",
		Port:      443,
		Transport: "ws",
		Credentials: Credentials{
			UUID:     "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
			Password: "super-secret-password",
		},
	}

	if err := prof.Validate(); err != nil {
		t.Fatalf("validation failed: %v", err)
	}

	credStr := prof.Credentials.String()
	if credStr != "[REDACTED_CREDENTIALS]" {
		t.Fatalf("expected redacted credentials, got %s", credStr)
	}

	summary := prof.SafeLogSummary()
	if strings.Contains(summary, "super-secret-password") || strings.Contains(summary, "a1b2c3d4") {
		t.Fatalf("secrets leaked into SafeLogSummary: %s", summary)
	}
}

func TestProfileJSON(t *testing.T) {
	raw := `{
		"id": "node-vless-1",
		"name": "US Server",
		"protocol": "vless",
		"address": "1.2.3.4",
		"port": 8443,
		"transport": "tcp",
		"tls": {"enabled": true, "server_name": "example.com"},
		"credentials": {"uuid": "test-uuid"}
	}`

	prof, err := ParseProfileJSON([]byte(raw))
	if err != nil {
		t.Fatalf("ParseProfileJSON failed: %v", err)
	}

	if prof.HostPort() != "1.2.3.4:8443" {
		t.Fatalf("expected 1.2.3.4:8443, got %s", prof.HostPort())
	}
}
