package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/shisno2/MeowSTT/pkg/config"
	"github.com/shisno2/MeowSTT/pkg/core"
	"github.com/shisno2/MeowSTT/pkg/profile"
	"github.com/shisno2/MeowSTT/pkg/tun"
)

// Server provides an HTTP REST API for MeowVPN / client management.
type Server struct {
	engine     *core.Engine
	cfg        config.APIConfig
	httpServer *http.Server
	mu         sync.Mutex
}

// NewServer initializes the API server.
func NewServer(cfg config.APIConfig, engine *core.Engine) *Server {
	return &Server{
		engine: engine,
		cfg:    cfg,
	}
}

// Start begins serving API requests.
func (s *Server) Start() error {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/v1/health", s.handleHealth)
	mux.HandleFunc("/api/v1/status", s.handleStatus)
	mux.HandleFunc("/api/v1/statistics", s.handleStats)
	mux.HandleFunc("/api/v1/start", s.handleStart)
	mux.HandleFunc("/api/v1/stop", s.handleStop)
	mux.HandleFunc("/api/v1/reload", s.handleReload)
	mux.HandleFunc("/api/v1/profile", s.handleProfile)
	mux.HandleFunc("/api/v1/tun", s.handleTUN)

	s.httpServer = &http.Server{
		Addr:         s.cfg.ListenAddr,
		Handler:      s.authMiddleware(mux),
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	ln, err := net.Listen("tcp", s.cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("api listen %s failed: %w", s.cfg.ListenAddr, err)
	}

	go func() {
		_ = s.httpServer.Serve(ln)
	}()

	return nil
}

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.AuthToken != "" {
			token := r.Header.Get("Authorization")
			expected := "Bearer " + s.cfg.AuthToken
			if token != expected {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(map[string]any{
		"status": "ok",
		"time":   time.Now().Unix(),
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	json.NewEncoder(w).Encode(map[string]any{
		"running": s.engine.IsRunning(),
	})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	stats := s.engine.Stats()
	json.NewEncoder(w).Encode(stats)
}

func (s *Server) handleStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	if err := s.engine.Start(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"status": "engine started"})
}

func (s *Server) handleStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	if err := s.engine.Stop(); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"status": "engine stopped"})
}

func (s *Server) handleReload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var newCfg config.Config
	if err := json.NewDecoder(r.Body).Decode(&newCfg); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"bad json: %s"}`, err.Error()), http.StatusBadRequest)
		return
	}
	if err := s.engine.Reload(&newCfg); err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"reload failed: %s"}`, err.Error()), http.StatusBadRequest)
		return
	}
	json.NewEncoder(w).Encode(map[string]string{"status": "engine reloaded"})
}

func (s *Server) handleProfile(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		prof := s.engine.GetProfile()
		if prof == nil {
			json.NewEncoder(w).Encode(map[string]any{"profile": nil})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"profile": prof})

	case http.MethodPost:
		var prof profile.ServerProfile
		if err := json.NewDecoder(r.Body).Decode(&prof); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"bad json: %s"}`, err.Error()), http.StatusBadRequest)
			return
		}
		if err := s.engine.SetProfile(&prof); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		json.NewEncoder(w).Encode(map[string]string{"status": "profile updated"})

	case http.MethodDelete:
		_ = s.engine.SetProfile(nil)
		json.NewEncoder(w).Encode(map[string]string{"status": "profile cleared"})

	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleTUN(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		json.NewEncoder(w).Encode(map[string]any{
			"tun_enabled": s.engine.IsTUNEnabled(),
		})

	case http.MethodPost:
		var req struct {
			Enabled bool   `json:"enabled"`
			Name    string `json:"name,omitempty"`
			MTU     int    `json:"mtu,omitempty"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"bad json: %s"}`, err.Error()), http.StatusBadRequest)
			return
		}

		if req.Enabled {
			if err := s.engine.StartTUN(configTUN(req.Name, req.MTU)); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"status": "tun started", "tun_enabled": true})
		} else {
			if err := s.engine.StopTUN(); err != nil {
				w.WriteHeader(http.StatusBadRequest)
				json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"status": "tun stopped", "tun_enabled": false})
		}

	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

// Close terminates the HTTP API.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.httpServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return s.httpServer.Shutdown(ctx)
	}
	return nil
}

func configTUN(name string, mtu int) tun.Config {
	return tun.Config{
		Name: name,
		MTU:  mtu,
	}
}
