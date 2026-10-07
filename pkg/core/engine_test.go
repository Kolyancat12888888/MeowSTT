package core

import (
	"testing"

	"github.com/shisno2/MeowSTT/pkg/config"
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
