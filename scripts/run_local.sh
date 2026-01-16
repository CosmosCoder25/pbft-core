#!/bin/bash

# Ensure we are in root
cd "$(dirname "$0")/.."

# Build
echo "Building node..."
go build -o bin/node cmd/node/main.go

# Generate Local Configs if not exist
mkdir -p deploy/configs_local

# Helper to gen config
gen_config() {
    ID=$1
    PORT=$2
    cat > deploy/configs_local/${ID}.json <<EOF
{
  "node_id": "${ID}",
  "port": "${PORT}",
  "priv_key": "28d2c9afef0c865d4bdaea5e443ebc8d1c909374bea54186719a5fc2c10d14981f1de95a78c868abd1c9a887b754fbf0357201c8885b02f0c0eb8aa8d8bc9be2",
  "peers": [
    {"id": "node0", "uri": "http://127.0.0.1:8080", "pub_key": "1f1de95a78c868abd1c9a887b754fbf0357201c8885b02f0c0eb8aa8d8bc9be2"},
    {"id": "node1", "uri": "http://127.0.0.1:8081", "pub_key": "4a80a85622a6789c014b69b71b2221f9e4d4136942c0b5582a5bf3d2b86f2186"},
    {"id": "node2", "uri": "http://127.0.0.1:8082", "pub_key": "da56dd87d4b7ad620870ed84dea60a029156bb9f30ede5bd373ccb14aeb31ba0"},
    {"id": "node3", "uri": "http://127.0.0.1:8083", "pub_key": "8c6d415626653f61767b4009dff3748d3e22644ea4188e1b2a726b0e5c95e9da"}
  ],
  "storage_dir": "/tmp/pbft_local/${ID}"
}
EOF
}

echo "Generating local configs..."
gen_config "node0" "8080"
gen_config "node1" "8081"
gen_config "node2" "8082"
gen_config "node3" "8083"

# Setup Logs
mkdir -p logs

echo "Starting Nodes..."
./bin/node -config deploy/configs_local/node0.json > logs/node0.log 2>&1 &
PID0=$!
./bin/node -config deploy/configs_local/node1.json > logs/node1.log 2>&1 &
PID1=$!
./bin/node -config deploy/configs_local/node2.json > logs/node2.log 2>&1 &
PID2=$!
./bin/node -config deploy/configs_local/node3.json > logs/node3.log 2>&1 &
PID3=$!

echo "Nodes started with PIDs: $PID0, $PID1, $PID2, $PID3"
echo "Tailing logs... (Press Ctrl+C to stop all)"

trap "kill $PID0 $PID1 $PID2 $PID3; exit" SIGINT SIGTERM

tail -f logs/node*.log
