#!/bin/bash
cd "$(dirname "$0")/.."

# Build
echo "Building node..."
go build -o bin/node cmd/node/main.go

# Generate Local Configs if not exist
mkdir -p deploy/configs_local
mkdir -p logs

gen_config() {
    ID=$1
    PORT=$2
    cat > deploy/configs_local/${ID}.json <<EOF
{
  "node_id": "${ID}",
  "port": "${PORT}",
  "priv_key": "28d2c9afef0c865d4bdaea5e443ebc8d1c909374bea54186719a5fc2c10d14981f1de95a78c868abd1c9a887b754fbf0357201c8885b02f0c0eb8aa8d8bc9be2",
  "pub_key": "1f1de95a78c868abd1c9a887b754fbf0357201c8885b02f0c0eb8aa8d8bc9be2",
  "peers": [
    {"id": "node0", "uri": "http://127.0.0.1:9000", "pub_key": "1f1de95a78c868abd1c9a887b754fbf0357201c8885b02f0c0eb8aa8d8bc9be2"},
    {"id": "node1", "uri": "http://127.0.0.1:9001", "pub_key": "4a80a85622a6789c014b69b71b2221f9e4d4136942c0b5582a5bf3d2b86f2186"},
    {"id": "node2", "uri": "http://127.0.0.1:9002", "pub_key": "da56dd87d4b7ad620870ed84dea60a029156bb9f30ede5bd373ccb14aeb31ba0"},
    {"id": "node3", "uri": "http://127.0.0.1:9003", "pub_key": "8c6d415626653f61767b4009dff3748d3e22644ea4188e1b2a726b0e5c95e9da"}
  ],
  "storage_dir": "/tmp/pbft_local/${ID}"
}
EOF
}

echo "Generating local configs..."
gen_config "node0" "9000"
gen_config "node1" "9001"
gen_config "node2" "9002"
gen_config "node3" "9003"

echo "Setup complete."
