package consensus

import (
	"fmt"
	"testing"
	"time"

	"pbft-core/pkg/config"
	"pbft-core/pkg/core"
	"pbft-core/pkg/crypto"
	"pbft-core/pkg/network"
	"pbft-core/pkg/store"
)

func createTestEngine(id string) (*Engine, *network.MockTransport, map[string]string) {
	mockNet := network.NewMockTransport(id)
	mockStore := store.NewMemoryStore("")

	// Generate keys for all nodes
	keys := make(map[string]string) // NodeID -> PrivKey
	peers := make([]config.Peer, 4)
	for i := 0; i < 4; i++ {
		nodeID := fmt.Sprintf("node%d", i)
		pub, priv, _ := crypto.GenerateKey()
		keys[nodeID] = priv
		peers[i] = config.Peer{
			ID:     nodeID,
			URI:    nodeID,
			PubKey: pub,
		}
	}

	cfg := &config.Config{
		NodeID:  id,
		PrivKey: keys[id],
		Peers:   peers,
	}

	engine := NewEngine(cfg, mockStore, mockNet)
	engine.Start()
	return engine, mockNet, keys
}

func TestHandlePrePrepare(t *testing.T) {
	e, mockNet, keys := createTestEngine("node1") // node1 is a validator

	// Setup a leader node0
	// We manually construct a PrePrepare message from node0
	block := &core.Block{
		Index:     1,
		Txns:      []core.Transaction{{ID: "tx1", Payload: []byte("foo")}},
		Timestamp: time.Now().Unix(),
		Proposer:  "node0",
	}
	block.Hash = core.CalculateBlockHash(block)

	msg := &core.ConsensusMessage{
		Type:     core.MsgPrePrepare,
		View:     0,
		Sequence: 1,
		Digest:   block.Hash,
		NodeID:   "node0",
		Block:    block,
	}
	sig, _ := crypto.Sign(keys["node0"], msg)
	msg.Signature = sig

	// We expect node1 to broadcast a PREPARE message after receiving PRE-PREPARE
	prepareReceived := make(chan *core.ConsensusMessage, 1)
	mockNet.SetHook("PREPARE", func(m *core.ConsensusMessage) bool {
		prepareReceived <- m
		return true
	})

	// Inject message
	mockNet.ConsumerChan <- msg

	select {
	case m := <-prepareReceived:
		if m.Type != core.MsgPrepare {
			t.Errorf("Expected PREPARE, got %s", m.Type)
		}
		if m.Digest != block.Hash {
			t.Errorf("Expected digest %s, got %s", block.Hash, m.Digest)
		}
		if m.NodeID != "node1" {
			t.Errorf("Expected sender node1, got %s", m.NodeID)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("Timeout waiting for PREPARE message")
	}

	// Verify state
	e.mu.RLock()
	defer e.mu.RUnlock()
	if e.CurrentPhase != PhasePrePrepared {
		t.Errorf("Expected phase PRE-PREPARED, got %s", e.CurrentPhase)
	}
	if e.CurrentBlock == nil {
		t.Error("Expected CurrentBlock to be set")
	}
}

func TestHandlePrepare_Quorum(t *testing.T) {
	e, mockNet, keys := createTestEngine("node0")
	// Set initial state to PrePrepared
	block := &core.Block{Index: 1, Hash: "hash1"}
	e.CurrentBlock = block
	e.CurrentPhase = PhasePrePrepared
	e.Sequence = 0
	e.View = 0

	// Add own vote first (as if we sent it)
	e.addPrepareVote("hash1", "node0")

	// We expect a COMMIT message once we hit quorum (2f+1 = 3)
	commitReceived := make(chan *core.ConsensusMessage, 1)
	mockNet.SetHook("COMMIT", func(m *core.ConsensusMessage) bool {
		commitReceived <- m
		return true
	})

	// Simulate receiving PREPARE from node1
	msg1 := &core.ConsensusMessage{
		Type:     core.MsgPrepare,
		View:     0,
		Sequence: 1,
		Digest:   "hash1",
		NodeID:   "node1",
	}
	sig1, _ := crypto.Sign(keys["node1"], msg1)
	msg1.Signature = sig1
	mockNet.ConsumerChan <- msg1

	// Check: Should NOT send commit yet (only 2 votes: node0, node1)
	select {
	case <-commitReceived:
		t.Fatal("Should not have sent COMMIT yet (only 2 votes)")
	case <-time.After(500 * time.Millisecond):
		// OK
	}

	// Simulate receiving PREPARE from node2
	msg2 := &core.ConsensusMessage{
		Type:     core.MsgPrepare,
		View:     0,
		Sequence: 1,
		Digest:   "hash1",
		NodeID:   "node2",
	}
	sig2, _ := crypto.Sign(keys["node2"], msg2)
	msg2.Signature = sig2
	mockNet.ConsumerChan <- msg2

	// Check: Should send COMMIT now (3 votes)
	select {
	case m := <-commitReceived:
		if m.Type != core.MsgCommit {
			t.Errorf("Expected COMMIT, got %s", m.Type)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("Timeout waiting for COMMIT message")
	}

	e.mu.RLock()
	if e.CurrentPhase != PhasePrepared {
		t.Errorf("Expected phase PREPARED, got %s", e.CurrentPhase)
	}
	e.mu.RUnlock()
}

func TestHandleCommit_Consensus(t *testing.T) {
	e, _, keys := createTestEngine("node0")
	block := &core.Block{Index: 1, Hash: "hash1", Txns: []core.Transaction{}, Timestamp: 12345}
	e.CurrentBlock = block
	e.CurrentPhase = PhasePrepared
	e.Sequence = 0

	// Pre-fill commit votes
	e.addCommitVote("hash1", "node0")
	e.addCommitVote("hash1", "node1")

	// Send 3rd COMMIT to trigger completion
	msg := &core.ConsensusMessage{
		Type:     core.MsgCommit,
		View:     0,
		Sequence: 1,
		Digest:   "hash1",
		NodeID:   "node2",
	}
	sig, _ := crypto.Sign(keys["node2"], msg)
	msg.Signature = sig

	// We need to access private method handleMessage or inject via network
	// Mock network injection is async, so we use it
	e.Network.(*network.MockTransport).ConsumerChan <- msg

	// Poll for state change
	success := false
	for i := 0; i < 30; i++ {
		e.mu.RLock()
		phase := e.CurrentPhase
		seq := e.Sequence
		e.mu.RUnlock()

		if phase == PhaseNew && seq == 1 {
			success = true
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	if !success {
		t.Fatalf("Failed to commit block. Phase: %s, Seq: %d", e.CurrentPhase, e.Sequence)
	}

	// Verify storage using the Public Store interface
	storedBlock, err := e.Store.GetLastBlock()
	if err != nil {
		t.Fatalf("Store error: %v", err)
	}
	if storedBlock.Index != 1 || storedBlock.Hash != "hash1" {
		t.Errorf("Block not stored correctly. Got: %+v", storedBlock)
	}
}
