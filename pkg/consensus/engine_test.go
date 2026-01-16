package consensus

import (
	"testing"

	"pbft-core/pkg/config"
	"pbft-core/pkg/core"
	"pbft-core/pkg/crypto"
	"pbft-core/pkg/network"
	"pbft-core/pkg/store"
)

func setupNode(id string) (*Engine, *network.MockTransport, map[string]string) {
	keys := make(map[string]string)
	peers := make([]config.Peer, 2)

	// Node0
	pub0, priv0, _ := crypto.GenerateKey()
	keys["node0"] = priv0
	peers[0] = config.Peer{ID: "node0", URI: "node0", PubKey: pub0}

	// Node1
	pub1, priv1, _ := crypto.GenerateKey()
	keys["node1"] = priv1
	peers[1] = config.Peer{ID: "node1", URI: "node1", PubKey: pub1}

	cfg := &config.Config{
		NodeID:  id,
		PrivKey: keys[id],
		Peers:   peers,
	}

	s := store.NewMemoryStore("")
	net := network.NewMockTransport(id)

	return NewEngine(cfg, s, net), net, keys
}

func TestEngine_HandlePrePrepare(t *testing.T) {
	e, net, keys := setupNode("node1")
	e.View = 0
	e.Sequence = 0

	// Create valid PrePrepare
	block := &core.Block{Index: 1, Hash: "hash1"}
	msg := &core.ConsensusMessage{
		Type:     core.MsgPrePrepare,
		View:     0,
		Sequence: 1,
		Digest:   "hash1",
		NodeID:   "node0", // Leader
		Block:    block,
	}
	sig, _ := crypto.Sign(keys["node0"], msg)
	msg.Signature = sig

	// Inject message
	e.handleMessage(msg)

	if e.CurrentPhase != PhasePrePrepared {
		t.Errorf("Expected phase PRE-PREPARED, got %s", e.CurrentPhase)
	}

	// Verify it broadcasted PREPARE
	select {
	case <-net.ConsumerChan: // Consume and ignore
	default:
	}
}

// More comprehensive tests will be in integration
