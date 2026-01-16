package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"pbft-core/pkg/config"
	"pbft-core/pkg/crypto"
)

func main() {
	// CLI Flags
	hostsFlag := flag.String("hosts", "", "Comma-separated list of hostnames/IPs for nodes (e.g. node0.com,node1.com...)")
	portFlag := flag.Int("port", 8080, "Base start port")
	outDirFlag := flag.String("out", "./config", "Output directory")
	flag.Parse()

	// Define 4 nodes
	nodeIDs := []string{"node0", "node1", "node2", "node3"}
	basePort := *portFlag
	outputDir := *outDirFlag

	// Parse Hosts
	var hosts []string
	if *hostsFlag != "" {
		hosts = strings.Split(*hostsFlag, ",")
		if len(hosts) != len(nodeIDs) {
			fmt.Printf("Error: Expected %d hosts, got %d\n", len(nodeIDs), len(hosts))
			os.Exit(1)
		}
	} else {
		// Default to localhost
		hosts = make([]string, len(nodeIDs))
		for i := range hosts {
			hosts[i] = "localhost"
		}
	}

	if err := os.MkdirAll(outputDir, 0755); err != nil {
		panic(err)
	}

	peers := make([]config.Peer, len(nodeIDs))
	privKeys := make([]string, len(nodeIDs))
	pubKeys := make([]string, len(nodeIDs))

	// Generate keys for all nodes first
	for i, id := range nodeIDs {
		pub, priv, err := crypto.GenerateKey()
		if err != nil {
			panic(err)
		}
		privKeys[i] = priv
		pubKeys[i] = pub

		// URI construction logic:
		// If custom hosts provided, assume they might include scheme/port or be raw domains.
		// For simplicity, if it starts with http, use as is. Else add http:// + port.
		host := hosts[i]
		var uri string
		if strings.HasPrefix(host, "http") {
			uri = host
		} else {
			uri = fmt.Sprintf("http://%s:%d", host, basePort+i)
		}

		peers[i] = config.Peer{
			ID:     id,
			URI:    uri,
			PubKey: pub,
		}
	}

	// Create config files
	for i, id := range nodeIDs {
		cfg := config.Config{
			NodeID:     id,
			Port:       fmt.Sprintf(":%d", basePort+i),
			PrivKey:    privKeys[i],
			PubKey:     pubKeys[i],
			Peers:      peers,
			StorageDir: fmt.Sprintf("./data/%s", id),
		}

		filePath := filepath.Join(outputDir, fmt.Sprintf("%s.json", id))
		file, err := os.Create(filePath)
		if err != nil {
			panic(err)
		}

		encoder := json.NewEncoder(file)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(cfg); err != nil {
			panic(err)
		}
		file.Close()
		fmt.Printf("Generated config for %s at %s (URI: %s)\n", id, filePath, peers[i].URI)
	}
}
