# PBFT Core

A production-grade implementation of Practical Byzantine Fault Tolerance (PBFT) consensus mechanism in Go.

## Architecture

The system is designed with strict separation of concerns:

- **`pkg/consensus`**: Implements the PBFT State Machine (PrePrepare -> Prepare -> Commit).
- **`pkg/network`**: Handles P2P communication via HTTP.
- **`pkg/store`**: Manages the ledger (Blockchain) persistence.
- **`pkg/crypto`**: Handles Ed25519 signatures and verification.
- **`cmd/node`**: The main executable that wires everything together.

### Consensus Flow

1.  **Pre-Prepare**: Leader proposes a block.
2.  **Prepare**: Nodes validate proposal and multicast votes.
3.  **Commit**: Upon receiving 2f+1 Prepare votes, nodes multicast Commit votes.
4.  **Finalize**: Upon receiving 2f+1 Commit votes, the block is appended to the ledger.

## Requirements

- Go 1.20+
- Docker & Docker Compose

## Quick Start (Multi-Node Local Cluster)

We use Docker Compose to spin up a 4-node cluster (handling `f=1` fault tolerance).

1.  **Generate Keys & Configs**:
    ```bash
    go run cmd/gen_config/main.go
    ```
    This creates `config/node[0-3].json` and `data/` directories.

2.  **Fix Permissions**:
    Since the application runs as a non-root user (`appuser` UID 1000) inside Docker, ensure your `data` directory is writable:
    ```bash
    # Ensure current user owns the data directory or it allows writes
    mkdir -p data
    sudo chown -R 1000:1000 data/
    ```

3.  **Start Cluster**:
    ```bash
    docker-compose up --build
    ```

4.  **Verify**:
    - Observe logs for `COMMITTING BLOCK #X`.
    - Node 0 (Leader) will automatically propose blocks if transactions are submitted.

## Troubleshooting

### Permission Denied (open ledger.json)
If you see `failed to open store file: ... permission denied`, it is because the Docker container runs as a non-root user.
Run:
```bash
sudo chown -R 1000:1000 data/
```

## Structure

```
.
├── cmd/
│   ├── node/           # Entry point
│   └── gen_config/     # Config generator
├── pkg/
│   ├── config/         # Configuration logic
│   ├── consensus/      # PBFT Core Logic
│   ├── core/           # Shared types (Block, Transaction)
│   ├── crypto/         # Signatures
│   ├── network/        # HTTP Transport
│   └── store/          # Ledger Storage
├── config/             # Generated configs
├── data/               # Persistent storage (ledger)
├── Dockerfile
└── docker-compose.yaml
```
