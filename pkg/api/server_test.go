package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shisno2/MeowSTT/pkg/config"
	"github.com/shisno2/MeowSTT/pkg/core"
)

func TestAPIEndpoints(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Inbounds.TCPAddr = "127.0.0.1:0"
	cfg.Inbounds.UDPAddr = "127.0.0.1:0"

	engine, err := core.NewEngine(cfg)
	if err != nil {
		t.Fatalf("core.NewEngine failed: %v", err)
	}

	apiServer := NewServer(config.APIConfig{
		ListenAddr: "127.0.0.1:0",
		AuthToken:  "test-secret",
	}, engine)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/health", apiServer.handleHealth)
	mux.HandleFunc("/api/v1/status", apiServer.handleStatus)
	mux.HandleFunc("/api/v1/statistics", apiServer.handleStats)

	handler := apiServer.authMiddleware(mux)

	// Test unauthorized
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized, got %d", rr.Code)
	}

	// Test authorized health
	req = httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	req.Header.Set("Authorization", "Bearer test-secret")
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), `"status":"ok"`) {
		t.Fatalf("unexpected body: %s", rr.Body.String())
	}

	// Test profile endpoint GET (initially nil)
	mux.HandleFunc("/api/v1/profile", apiServer.handleProfile)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/profile", nil)
	req.Header.Set("Authorization", "Bearer test-secret")
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for profile, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), `"profile":null`) {
		t.Fatalf("expected profile:null, got %s", rr.Body.String())
	}

	// Test TUN endpoints
	mux.HandleFunc("/api/v1/tun", apiServer.handleTUN)
	req = httptest.NewRequest(http.MethodGet, "/api/v1/tun", nil)
	req.Header.Set("Authorization", "Bearer test-secret")
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for tun, got %d", rr.Code)
	}
	if !strings.Contains(rr.Body.String(), `"tun_enabled":false`) {
		t.Fatalf("expected tun_enabled:false, got %s", rr.Body.String())
	}

	// Enable TUN
	req = httptest.NewRequest(http.MethodPost, "/api/v1/tun", strings.NewReader(`{"enabled":true,"name":"meowtest0","mtu":1500}`))
	req.Header.Set("Authorization", "Bearer test-secret")
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for enable tun, got %d", rr.Code)
	}

	// Disable TUN
	req = httptest.NewRequest(http.MethodPost, "/api/v1/tun", strings.NewReader(`{"enabled":false}`))
	req.Header.Set("Authorization", "Bearer test-secret")
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for disable tun, got %d", rr.Code)
	}
}
