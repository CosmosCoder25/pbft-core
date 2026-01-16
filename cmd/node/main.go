package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/exp/slog"

	"pbft-core/pkg/config"
	"pbft-core/pkg/consensus"
	"pbft-core/pkg/network"
	"pbft-core/pkg/store"
)

func main() {
	configPath := flag.String("config", "", "Path to configuration file")
	flag.Parse()

	// Initialize Logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if *configPath == "" {
		slog.Error("Please provide -config flag")
		os.Exit(1)
	}

	// Load Config
	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		slog.Error("Failed to load config", "error", err)
		os.Exit(1)
	}

	slog.Info("Starting Node", "node_id", cfg.NodeID, "port", cfg.Port)

	// Ensure storage directory exists
	if err := os.MkdirAll(cfg.StorageDir, 0755); err != nil {
		slog.Error("Failed to create storage dir", "error", err)
		os.Exit(1)
	}

	// Initialize Store
	storeFile := fmt.Sprintf("%s/ledger.json", cfg.StorageDir)
	s, err := store.NewDiskStore(storeFile)
	if err != nil {
		slog.Error("Failed to initialize store", "error", err)
		os.Exit(1)
	}

	// Initialize Network
	peerURIs := make([]string, 0)
	for _, p := range cfg.Peers {
		if p.ID != cfg.NodeID {
			peerURIs = append(peerURIs, p.URI)
		}
	}

	net := network.NewHTTPTransport(cfg.Port, peerURIs)

	// Initialize Engine
	engine := consensus.NewEngine(cfg, s, net)

	// Start Network
	if err := net.Start(); err != nil {
		slog.Error("Failed to start network", "error", err)
		os.Exit(1)
	}

	// Start Engine
	engine.Start()

	// Wait for interrupt
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM)
	sig := <-ch
	slog.Info("Received signal, shutting down...", "signal", sig)

	// Graceful Shutdown
	engine.Stop()
	if err := net.Stop(); err != nil {
		slog.Error("Failed to stop network", "error", err)
	}
	slog.Info("Shutdown complete")
}
