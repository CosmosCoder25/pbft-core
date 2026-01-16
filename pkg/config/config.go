package config

import (
	"encoding/json"
	"os"
)

type Peer struct {
	ID     string `json:"id"`
	URI    string `json:"uri"` // http://IP:PORT
	PubKey string `json:"pub_key"`
}

type Config struct {
	NodeID     string `json:"node_id"`
	Port       string `json:"port"`
	PrivKey    string `json:"priv_key"`
	PubKey     string `json:"pub_key"`
	Peers      []Peer `json:"peers"`
	StorageDir string `json:"storage_dir"`
}

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}
