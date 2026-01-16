#!/bin/bash
cd "$(dirname "$0")/.."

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
echo "Tailing logs (Ctrl+C to stop)..."

trap "kill $PID0 $PID1 $PID2 $PID3; exit" SIGINT SIGTERM

tail -f logs/node*.log
