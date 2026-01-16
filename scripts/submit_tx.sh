#!/bin/bash

PORT=${1:-9000}
RAW_DATA=${2:-"client-tx"}
# Base64 encode the input data (standard for blockchain payloads)
PAYLOAD=$(echo -n "$RAW_DATA" | base64 | tr -d '\n')
ID=$(date +%s)

echo "Sending Payload: '$RAW_DATA' (Base64: $PAYLOAD)"

curl -X POST http://localhost:$PORT/submit \
  -H "Content-Type: application/json" \
  -d '{
    "id": "tx-'$ID'",
    "payload": "'$PAYLOAD'",
    "timestamp": '$ID',
    "client_id": "client1"
  }'

echo -e "\nSubmitted tx-$ID to port $PORT"
