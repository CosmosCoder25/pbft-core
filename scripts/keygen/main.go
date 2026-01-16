package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"pbft-core/pkg/config"
	"pbft-core/pkg/crypto"
)

func main() {
	nodeCount := 4

	peers := []config.Peer{}
	configs := []*config.Config{}

	// 1. Generate Keys and Base Configs
	for i := 0; i < nodeCount; i++ {
		pub, priv, _ := crypto.GenerateKey()
		nodeID := fmt.Sprintf("node%d", i)
		uri := fmt.Sprintf("http://%s:%s", nodeID, "8080") // Internal Docker URI

		peers = append(peers, config.Peer{
			ID:     nodeID,
			URI:    uri,
			PubKey: pub,
		})

		configs = append(configs, &config.Config{
			NodeID:     nodeID,
			Port:       "8080",
			PrivKey:    priv,
			StorageDir: fmt.Sprintf("/data/%s", nodeID),
		})
	}

	// 2. Assign Peers and Write
	_ = os.MkdirAll("deploy/configs", 0755)

	for i, cfg := range configs {
		cfg.Peers = peers

		data, _ := json.MarshalIndent(cfg, "", "  ")
		filename := filepath.Join("deploy/configs", fmt.Sprintf("node%d.json", i))
		if err := os.WriteFile(filename, data, 0644); err != nil {
			panic(err)
		}
		fmt.Printf("Generated config for %s: %s\n", cfg.NodeID, filename)
	}
}
