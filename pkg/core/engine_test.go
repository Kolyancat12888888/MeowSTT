package core

import (
	"testing"

	"github.com/shisno2/MeowSTT/pkg/config"
	"github.com/shisno2/MeowSTT/pkg/profile"
)

func TestEngineLifecycle(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Inbounds.TCPAddr = "127.0.0.1:0"
	cfg.Inbounds.UDPAddr = "127.0.0.1:0"

	engine, err := NewEngine(cfg)
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}

	if engine.IsRunning() {
		t.Fatalf("expected engine not running initially")
	}

	if err := engine.Start(); err != nil {
		t.Fatalf("engine.Start failed: %v", err)
	}

	if !engine.IsRunning() {
		t.Fatalf("expected engine to be running")
	}

	stats := engine.Stats()
	if stats.Timestamp.IsZero() {
		t.Fatalf("invalid stats snapshot")
	}

	// Reload
	newCfg := config.DefaultConfig()
	newCfg.Inbounds.TCPAddr = "127.0.0.1:0"
	newCfg.Inbounds.UDPAddr = "127.0.0.1:0"
	if err := engine.Reload(newCfg); err != nil {
		t.Fatalf("engine.Reload failed: %v", err)
	}

	if err := engine.Stop(); err != nil {
		t.Fatalf("engine.Stop failed: %v", err)
	}

	if engine.IsRunning() {
		t.Fatalf("expected engine to be stopped")
	}
}

func TestEngineProfileSwitching(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Inbounds.TCPAddr = "127.0.0.1:0"
	cfg.Inbounds.UDPAddr = "127.0.0.1:0"

	engine, err := NewEngine(cfg)
	if err != nil {
		t.Fatalf("NewEngine failed: %v", err)
	}

	if err := engine.Start(); err != nil {
		t.Fatalf("engine.Start failed: %v", err)
	}
	defer engine.Stop()

	// Switch to direct profile
	prof := &profile.ServerProfile{
		ID:        "prof-direct-1",
		Name:      "Local Direct",
		Protocol:  "direct",
		Address:   "127.0.0.1",
		Port:      80,
		Transport: "direct",
	}

	if err := engine.SetProfile(prof); err != nil {
		t.Fatalf("SetProfile failed: %v", err)
	}

	active := engine.GetProfile()
	if active == nil || active.ID != "prof-direct-1" {
		t.Fatalf("expected active profile prof-direct-1, got %v", active)
	}

	// Clear profile
	if err := engine.SetProfile(nil); err != nil {
		t.Fatalf("SetProfile(nil) failed: %v", err)
	}

	if engine.GetProfile() != nil {
		t.Fatalf("expected nil active profile after clear")
	}
}
