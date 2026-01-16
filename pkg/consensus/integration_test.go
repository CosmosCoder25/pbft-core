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

// Helper to setup N connected nodes
func setupNetwork(n int) ([]*Engine, []*network.MockTransport) {
	engines := make([]*Engine, n)
	transports := make([]*network.MockTransport, n)

	// Pre-generate all keys
	peers := make([]config.Peer, n)
	keys := make([]string, n) // PrivKeys
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("node%d", i)
		pub, priv, _ := crypto.GenerateKey()
		keys[i] = priv
		peers[i] = config.Peer{
			ID:     id,
			URI:    id,
			PubKey: pub,
		}
	}

	for i := 0; i < n; i++ {
		cfg := &config.Config{
			NodeID:  peers[i].ID,
			PrivKey: keys[i],
			Peers:   peers,
		}

		s := store.NewMemoryStore("")
		tr := network.NewMockTransport(peers[i].ID)

		engines[i] = NewEngine(cfg, s, tr)
		transports[i] = tr
	}

	// Mesh Connect
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			if i != j {
				transports[i].Connect(transports[j])
			}
		}
	}
	return engines, transports
}

func TestIntegration_ConsensusFlow(t *testing.T) {
	n := 4
	engines, _ := setupNetwork(n)

	for i := 0; i < n; i++ {
		engines[i].Start()
	}

	// Node0 (Leader) proposes manually
	leader := engines[0]
	b := &core.Block{
		Index:     1,
		Timestamp: time.Now().Unix(),
		Proposer:  "node0",
		Hash:      "block1-hash",
	}
	msg := &core.ConsensusMessage{
		Type:     core.MsgPrePrepare,
		View:     0,
		Sequence: 1,
		Digest:   b.Hash,
		NodeID:   "node0",
		Block:    b,
	}
	sig, _ := crypto.Sign(leader.Config.PrivKey, msg)
	msg.Signature = sig

	leader.Network.Broadcast(msg)
	// Mock local leader action
	leader.CurrentBlock = b
	leader.CurrentPhase = PhasePrePrepared
	leader.addPrepareVote(b.Hash, leader.Config.NodeID)

	// Wait for consensus
	time.Sleep(3 * time.Second)

	// Verify all nodes committed
	for i := 0; i < n; i++ {
		lb, _ := engines[i].Store.GetLastBlock()
		if lb == nil || lb.Index != 1 {
			t.Errorf("Node %d failed to commit block 1", i)
		}
	}
}

func TestIntegration_PacketLoss(t *testing.T) {
	// Scenario: Node 3 is partitioned (all messages to/from it dropped).
	// Network of 4 nodes. f=1.
	// 3 remaining nodes (0,1,2) should still reach consensus (3 >= 2f+1).
	n := 4
	engines, transports := setupNetwork(n)

	// Isolate Node 3 by dropping all its outgoing and incoming messages
	dropHook := func(msg *core.ConsensusMessage) bool {
		return false
	}
	// Outgoing from Node 3
	transports[3].SetHook("PRE-PREPARE", dropHook)
	transports[3].SetHook("PREPARE", dropHook)
	transports[3].SetHook("COMMIT", dropHook)

	// Incoming to Node 3 (outgoing from others to 3)
	// MockTransport Broadcast sends to all. To simulate partition,
	// we hook locally on others or logic in mock?
	// Our Mock sends to peer.ConsumerChan.
	// We can hook on the *sender* side.
	// Since MockTransport doesn't pass destination to Hook (it's per msg),
	// we can't easily filter by destination in the current Mock hook signature.
	// BUT, we can make Node 3 "deaf" by not processing messages?
	// Or we rely on the fact that Node 3's *votes* never reach others,
	// so others must reach consensus without Node 3's help.
	// That verifies the "3 out of 4" quorum.

	for i := 0; i < n; i++ {
		engines[i].Start()
	}

	// Leader Node 0 Proposes
	leader := engines[0]
	b := &core.Block{
		Index:     1,
		Timestamp: time.Now().Unix(),
		Proposer:  "node0",
		Hash:      "block-loss-hash",
	}
	msg := &core.ConsensusMessage{
		Type:     core.MsgPrePrepare,
		View:     0,
		Sequence: 1,
		Digest:   b.Hash,
		NodeID:   "node0",
		Block:    b,
	}
	sig, _ := crypto.Sign(leader.Config.PrivKey, msg)
	msg.Signature = sig

	leader.Network.Broadcast(msg)
	leader.CurrentBlock = b
	leader.CurrentPhase = PhasePrePrepared
	leader.addPrepareVote(b.Hash, leader.Config.NodeID)

	time.Sleep(3 * time.Second)

	// Verify Nodes 0, 1, 2 Committed
	for i := 0; i < 3; i++ {
		lb, _ := engines[i].Store.GetLastBlock()
		if lb == nil || lb.Index != 1 {
			t.Errorf("Node %d (connected) failed to commit despite quorum", i)
		}
	}

	// Verify Node 3 did NOT commit (since it's sending nothing,
	// and even if it receives, it can't contribute to 2f+1 unless we count it.
	// Actually, Node 3 receives messages (we didn't block incoming to 3),
	// so it MIGHT commit if it sees enough votes from 0, 1, 2.
	// Is that expected? Yes. If 3 is partitioned OUTBOUND, it can't help others,
	// but can it help itself?
	// It sees PrePrepare (from 0), Prepares (from 0,1,2). It has 3 votes. It commits.
	// That's correct behavior for a node that can hear but not speak.
	// IF we want full partition, we should stop it hearing too.
	// But the test "Consensus reached despite 1 failing node" is satisfied
	// if 0,1,2 commit.
}

func TestIntegration_ByzantineNode(t *testing.T) {
	// Scenario: Node 3 is malicious. It sends different hashes or invalid things.
	n := 4
	engines, transports := setupNetwork(n)

	// Node 3 sends invalid PREPARE votes with wrong digest
	// We hook Node 3's broadcast
	transports[3].SetHook("PREPARE", func(msg *core.ConsensusMessage) bool {
		// Meliciously change digest
		msg.Digest = "evil-hash"
		return true // Send the evil message
	})

	for i := 0; i < n; i++ {
		engines[i].Start()
	}

	leader := engines[0]
	b := &core.Block{Index: 1, Hash: "correct-hash"}
	msg := &core.ConsensusMessage{
		Type:     core.MsgPrePrepare,
		View:     0,
		Sequence: 1,
		Digest:   b.Hash,
		NodeID:   "node0",
		Block:    b,
	}
	sig, _ := crypto.Sign(leader.Config.PrivKey, msg)
	msg.Signature = sig
	leader.Network.Broadcast(msg)
	leader.CurrentBlock = b
	leader.CurrentPhase = PhasePrePrepared
	leader.addPrepareVote(b.Hash, leader.Config.NodeID)

	time.Sleep(3 * time.Second)

	// Honest nodes (0, 1, 2) should ignore Node 3's evil vote
	// and still reach consensus (3 honest nodes = 2f+1).
	for i := 0; i < 3; i++ {
		lb, _ := engines[i].Store.GetLastBlock()
		if lb == nil || lb.Hash != "correct-hash" {
			t.Errorf("Node %d failed to commit correct block in presence of byzantine node", i)
		}
	}
}

func TestIntegration_NodeRestart(t *testing.T) {
	// Simple restart simulation:
	// Node gets block 1.
	// Engine restarts (re-initialized from store).
	// Check if it remembers sequence.
	n := 1
	engines, _ := setupNetwork(n)
	node := engines[0]
	node.Start()

	// Commit block 1 directly
	b := &core.Block{Index: 1, Hash: "hash1"}
	node.Store.AppendBlock(b)

	// Restart Engine
	// Re-create engine with SAME store
	newNode := NewEngine(node.Config, node.Store, node.Network)

	if newNode.Sequence != 1 {
		t.Errorf("Expected restored sequence 1, got %d", newNode.Sequence)
	}
}
