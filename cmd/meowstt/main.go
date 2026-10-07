package main

import (
	"flag"
	"os"
	"os/signal"
	"syscall"

	"github.com/shisno2/MeowSTT/pkg/api"
	"github.com/shisno2/MeowSTT/pkg/config"
	"github.com/shisno2/MeowSTT/pkg/core"
	"github.com/shisno2/MeowSTT/pkg/logging"
)

func main() {
	configPath := flag.String("config", "", "Path to JSON configuration file")
	flag.Parse()

	logger := logging.Default
	logger.Info("Starting MeowSTT Core Engine...")

	var cfg *config.Config
	var err error

	if *configPath != "" {
		cfg, err = config.LoadFromFile(*configPath)
		if err != nil {
			logger.Error("Failed to load config from %s: %v", *configPath, err)
			os.Exit(1)
		}
	} else {
		logger.Warn("No config file provided. Using default in-memory config.")
		cfg = config.DefaultConfig()
	}

	engine, err := core.NewEngine(cfg)
	if err != nil {
		logger.Error("Failed to initialize engine: %v", err)
		os.Exit(1)
	}

	if err := engine.Start(); err != nil {
		logger.Error("Failed to start engine: %v", err)
		os.Exit(1)
	}

	var apiServer *api.Server
	if cfg.API.ListenAddr != "" {
		apiServer = api.NewServer(cfg.API, engine)
		if err := apiServer.Start(); err != nil {
			logger.Error("Failed to start API server on %s: %v", cfg.API.ListenAddr, err)
		} else {
			logger.Info("API server listening on %s", cfg.API.ListenAddr)
		}
	}

	// Wait for OS termination signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	logger.Info("Shutting down MeowSTT cleanly...")
	if apiServer != nil {
		_ = apiServer.Close()
	}
	_ = engine.Stop()
	logger.Info("MeowSTT exited cleanly.")
}
