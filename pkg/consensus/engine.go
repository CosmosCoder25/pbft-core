package consensus

import (
	"fmt"
	"sync"
	"time"

	"golang.org/x/exp/slog"

	"pbft-core/pkg/config"
	"pbft-core/pkg/core"
	"pbft-core/pkg/crypto"
	"pbft-core/pkg/network"
	"pbft-core/pkg/store"
)

type Phase string

const (
	PhaseNew         Phase = "NEW"
	PhasePrePrepared Phase = "PRE-PREPARED"
	PhasePrepared    Phase = "PREPARED"
	PhaseCommitted   Phase = "COMMITTED"
)

type Engine struct {
	mu      sync.RWMutex
	Config  *config.Config
	Store   store.Store
	Network network.Transport

	// Consensus State
	View         uint64
	Sequence     uint64
	CurrentPhase Phase

	// Message Logs [digest] -> NodeID -> Signature
	PrepareVotes map[string]map[string]bool
	CommitVotes  map[string]map[string]bool

	// Pending Block
	CurrentBlock *core.Block
	Mempool      []core.Transaction

	// View Change State
	ViewChangeVotes map[uint64]map[string]bool // View -> NodeID -> voted
	LivenessTimer   *time.Timer
	TimeoutDuration time.Duration

	// Control
	stopChan chan struct{}
	wg       sync.WaitGroup
}

func NewEngine(cfg *config.Config, store store.Store, net network.Transport) *Engine {
	// Initialize state from storage if needed (simplified to genesis for now)
	lastBlock, _ := store.GetLastBlock()
	seq := uint64(0)
	if lastBlock != nil {
		seq = lastBlock.Index
	}

	e := &Engine{
		Config:          cfg,
		Store:           store,
		Network:         net,
		View:            0,
		Sequence:        seq,
		CurrentPhase:    PhaseNew,
		PrepareVotes:    make(map[string]map[string]bool),
		CommitVotes:     make(map[string]map[string]bool),
		Mempool:         make([]core.Transaction, 0),
		ViewChangeVotes: make(map[uint64]map[string]bool),
		TimeoutDuration: 30 * time.Second, // 30s timeout for view change
		stopChan:        make(chan struct{}),
	}
	e.resetTimer()
	return e
}

func (e *Engine) Start() {
	slog.Info("Consensus Engine Started", "node", e.Config.NodeID)
	// Start consuming messages
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		for msg := range e.Network.Consumer() {
			e.handleMessage(msg)
		}
	}()

	// Start Ticker for operations
	e.wg.Add(1)
	go e.runTicker()
}

func (e *Engine) Stop() {
	slog.Info("Consensus Engine Stopping", "node", e.Config.NodeID)
	close(e.stopChan)
	if e.LivenessTimer != nil {
		e.LivenessTimer.Stop()
	}
	e.wg.Wait()
	slog.Info("Consensus Engine Stopped", "node", e.Config.NodeID)
}

func (e *Engine) runTicker() {
	defer e.wg.Done()
	ticker := time.NewTicker(200 * time.Millisecond) // check pool often
	defer ticker.Stop()

	for {
		select {
		case <-e.stopChan:
			return
		case <-ticker.C:
			// If leader, try to propose
			if e.isLeader() {
				e.leaderLoop()
			}
		case <-e.LivenessTimer.C:
			// Timeout!
			e.startViewChange()
		}
	}
}

func (e *Engine) resetTimer() {
	if e.LivenessTimer == nil {
		e.LivenessTimer = time.NewTimer(e.TimeoutDuration)
	} else {
		e.LivenessTimer.Stop()
		select {
		case <-e.LivenessTimer.C:
		default:
		}
		e.LivenessTimer.Reset(e.TimeoutDuration)
	}
}

func (e *Engine) isLeader() bool {
	// Dynamic Round-Robin: View % NumPeers
	// NodeID format: "nodeX"
	// Parse X
	var myID int
	fmt.Sscanf(e.Config.NodeID, "node%d", &myID)

	// Assumption: 4 nodes, IDs 0-3.
	leaderID := int(e.View) % 4
	return myID == leaderID
}

func (e *Engine) leaderLoop() {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.CurrentPhase != PhaseNew {
		return
	}

	// Check Mempool
	if len(e.Mempool) == 0 {
		return
	}

	// Propose a new block with ANY transactions in mempool
	// Take up to 10
	count := 10
	if len(e.Mempool) < count {
		count = len(e.Mempool)
	}
	txns := e.Mempool[:count]
	e.Mempool = e.Mempool[count:] // Remove from pool

	newSeq := e.Sequence + 1
	b := &core.Block{
		Index:     newSeq,
		PrevHash:  e.getWaitLastHash(),
		Timestamp: time.Now().Unix(),
		Proposer:  e.Config.NodeID,
		Txns:      txns,
	}
	b.Hash = core.CalculateBlockHash(b)

	// Create PrePrepare
	msg := &core.ConsensusMessage{
		Type:     core.MsgPrePrepare,
		View:     e.View,
		Sequence: newSeq,
		Digest:   b.Hash,
		NodeID:   e.Config.NodeID,
		Block:    b,
	}
	sig, _ := crypto.Sign(e.Config.PrivKey, msg)
	msg.Signature = sig

	e.CurrentBlock = b
	e.CurrentPhase = PhasePrePrepared
	slog.Info("Leader proposing block", "view", e.View, "block_index", b.Index, "txns", len(txns))

	go e.Network.Broadcast(msg)
}

func (e *Engine) startViewChange() {
	e.mu.Lock()
	defer e.mu.Unlock()

	newView := e.View + 1
	slog.Warn("View Change Timeout! Starting View Change", "node", e.Config.NodeID, "new_view", newView)

	// Reset timer to give time for view change
	e.LivenessTimer.Reset(e.TimeoutDuration * 2)

	// Broadcast ViewChange
	msg := &core.ConsensusMessage{
		Type:   core.MsgViewChange,
		View:   newView,
		NodeID: e.Config.NodeID,
	}
	// Sign
	sig, _ := crypto.Sign(e.Config.PrivKey, msg)
	msg.Signature = sig

	go e.Network.Broadcast(msg)

	// Process own vote
	e.handleViewChangeInternal(msg)
}

func (e *Engine) handleViewChange(msg *core.ConsensusMessage) {
	e.handleViewChangeInternal(msg)
}

func (e *Engine) handleViewChangeInternal(msg *core.ConsensusMessage) {
	if msg.View <= e.View {
		return
	}

	// Initialize map for this view
	if _, ok := e.ViewChangeVotes[msg.View]; !ok {
		e.ViewChangeVotes[msg.View] = make(map[string]bool)
	}

	// Record vote
	e.ViewChangeVotes[msg.View][msg.NodeID] = true

	slog.Info("Received ViewChange", "from", msg.NodeID, "view", msg.View, "total_votes", len(e.ViewChangeVotes[msg.View]))

	// Check quorum (2f+1 = 3)
	if len(e.ViewChangeVotes[msg.View]) >= 3 {
		// We have enough votes to switch view
		// But only the NEW Leader needs to act to send NEW-VIEW.
		// Others just wait for NEW-VIEW.

		// Who is the new leader?
		newLeaderID := int(msg.View) % 4
		var myID int
		fmt.Sscanf(e.Config.NodeID, "node%d", &myID)

		if myID == newLeaderID {
			// I am the new LEADER!
			// Send NEW-VIEW msg
			// For simplicity, we just declare View Change success.
			// In real PBFT, we'd include proof.
			e.sendNewView(msg.View)
		}
	}
}

func (e *Engine) sendNewView(view uint64) {
	// Only sent once per view
	if e.View >= view {
		return
	}

	slog.Info("!!! I AM THE NEW LEADER !!!", "view", view, "node", e.Config.NodeID)

	msg := &core.ConsensusMessage{
		Type:   core.MsgNewView,
		View:   view,
		NodeID: e.Config.NodeID,
	}
	sig, _ := crypto.Sign(e.Config.PrivKey, msg)
	msg.Signature = sig

	go e.Network.Broadcast(msg)

	// Also process locally
	e.enterView(view)
}

func (e *Engine) handleNewView(msg *core.ConsensusMessage) {
	if msg.View <= e.View {
		return
	}

	// Basic check: did this come from expected leader?
	expectedLeader := int(msg.View) % 4
	var senderID int
	fmt.Sscanf(msg.NodeID, "node%d", &senderID)
	if expectedLeader != senderID {
		slog.Warn("Invalid NEW-VIEW from unexpected leader", "expected_node_index", expectedLeader, "got_node", msg.NodeID)
		return
	}

	slog.Info("Accepting NEW-VIEW", "view", msg.View, "from", msg.NodeID)
	e.enterView(msg.View)
}

func (e *Engine) enterView(view uint64) {
	e.View = view
	e.CurrentPhase = PhaseNew
	e.PrepareVotes = make(map[string]map[string]bool)
	e.CommitVotes = make(map[string]map[string]bool)
	e.resetTimer()
}

func (e *Engine) getWaitLastHash() string {
	lb, _ := e.Store.GetLastBlock()
	if lb == nil {
		return "genesis"
	}
	return lb.Hash
}

func (e *Engine) handleMessage(msg *core.ConsensusMessage) {
	// Special case: MsgRequest comes from client or transport
	if msg.Type == core.MsgRequest {
		e.handleRequest(msg)
		return
	}

	// 1. Verify Signature OUTSIDE lock
	// In prod: Get PubKey from e.Config.Peers based on msg.NodeID
	// For this prototype, we assume we have a map or lookup.
	// We'll trust msg.NodeID matches a peer in Config.
	var pubKey string
	found := false
	for _, p := range e.Config.Peers {
		if p.ID == msg.NodeID {
			pubKey = p.PubKey
			found = true
			break
		}
	}

	// If self (just in case)
	if msg.NodeID == e.Config.NodeID {
		found = true
		pubKey = e.Config.PubKey
	}

	if !found {
		slog.Warn("Unknown peer", "node_id", msg.NodeID)
		return
	}

	// Verify
	// msg.Signature excludes itself?
	// We signed the STRUCT. `crypto.Verify` takes the struct and the sig.
	// But `msg.Signature` is IN the struct.
	// We need to verify a copy of the msg with Signature=nil
	msgCopy := *msg
	msgCopy.Signature = nil

	valid, err := crypto.Verify(pubKey, msgCopy, msg.Signature)
	if err != nil || !valid {
		slog.Warn("Invalid signature", "node_id", msg.NodeID, "error", err)
		return
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	switch msg.Type {
	case core.MsgPrePrepare:
		e.handlePrePrepare(msg)
	case core.MsgPrepare:
		e.handlePrepare(msg)
	case core.MsgCommit:
		e.handleCommit(msg)
	case core.MsgRequest:
		e.handleRequest(msg)
	case core.MsgViewChange:
		e.handleViewChange(msg)
	case core.MsgNewView:
		e.handleNewView(msg)
	}
}

func (e *Engine) handleRequest(msg *core.ConsensusMessage) {
	if msg.Request == nil {
		return
	}
	// Basic validation could go here
	slog.Info("Received transaction", "node", e.Config.NodeID, "tx_id", msg.Request.ID)

	// Optimization: Prevent DDoS / OOM
	if len(e.Mempool) > 5000 {
		slog.Warn("Mempool full, dropping transaction", "tx_id", msg.Request.ID)
		return
	}

	// Add to mempool
	// Check for duplicates? For now simple append
	e.Mempool = append(e.Mempool, *msg.Request)
}

func (e *Engine) handlePrePrepare(msg *core.ConsensusMessage) {
	if msg.Sequence <= e.Sequence {
		return // Old message
	}
	// Accept basics
	e.CurrentBlock = msg.Block
	e.CurrentPhase = PhasePrePrepared

	// Send PREPARE
	vote := &core.ConsensusMessage{
		Type:     core.MsgPrepare,
		View:     e.View,
		Sequence: msg.Sequence,
		Digest:   msg.Digest,
		NodeID:   e.Config.NodeID,
	}
	sig, _ := crypto.Sign(e.Config.PrivKey, vote)
	vote.Signature = sig

	// Multicast Prepare
	go e.Network.Broadcast(vote)

	// Add own vote
	e.addPrepareVote(msg.Digest, e.Config.NodeID) // My vote
	e.addPrepareVote(msg.Digest, msg.NodeID)      // Leader's implicit vote
}

func (e *Engine) handlePrepare(msg *core.ConsensusMessage) {
	// Store vote
	if !e.addPrepareVote(msg.Digest, msg.NodeID) {
		return // Duplicate or invalid
	}

	// Check Quorum (2f). Total N=4, f=1. 2f=2.
	// We need 2f + 1 (including self) matches for safety?
	// PBFT: Prepared(m, v, n, i) if node i has PrePrepare and 2f Prepares.
	// We count total prepare votes including self.

	votes := len(e.PrepareVotes[msg.Digest])
	// Hardcoded N=4, f=1 for task context
	// Prepare Quorum = 2f = 2 (from other nodes) + 1 (self) ??
	// Actually usually it's 2f prepares from *others* matching the pre-prepare.
	// Let's stick to: we need 3 votes total (2f+1) to proceed to Commit.

	if votes >= 3 && e.CurrentPhase == PhasePrePrepared {
		e.CurrentPhase = PhasePrepared
		slog.Info("Reached PREPARE quorum", "digest", msg.Digest)

		// Send COMMIT
		commitMsg := &core.ConsensusMessage{
			Type:     core.MsgCommit,
			View:     e.View,
			Sequence: msg.Sequence,
			Digest:   msg.Digest,
			NodeID:   e.Config.NodeID,
		}
		sig, _ := crypto.Sign(e.Config.PrivKey, commitMsg)
		commitMsg.Signature = sig

		go e.Network.Broadcast(commitMsg)
		e.addCommitVote(msg.Digest, e.Config.NodeID)
	}
}

func (e *Engine) handleCommit(msg *core.ConsensusMessage) {
	if !e.addCommitVote(msg.Digest, msg.NodeID) {
		return
	}

	votes := len(e.CommitVotes[msg.Digest])
	// Commit Quorum 2f+1 = 3
	if votes >= 3 && e.CurrentPhase == PhasePrepared {
		e.CurrentPhase = PhaseCommitted
		e.commitBlock()
	}
}

func (e *Engine) commitBlock() {
	if e.CurrentBlock == nil {
		return
	}
	slog.Info("COMMITTING BLOCK", "block_index", e.CurrentBlock.Index, "hash", e.CurrentBlock.Hash)

	if err := e.Store.AppendBlock(e.CurrentBlock); err != nil {
		slog.Error("Failed to persist block", "error", err)
	}

	// Reset/Advance
	e.Sequence = e.CurrentBlock.Index // Update locally confirmed sequence
	// Cleanup votes for old rounds?
	// In simple impl, we just leave them or clean periodically.

	// Ready for next
	e.CurrentPhase = PhaseNew
	e.CurrentBlock = nil
	e.resetTimer()
}

func (e *Engine) addPrepareVote(digest, nodeID string) bool {
	if _, ok := e.PrepareVotes[digest]; !ok {
		e.PrepareVotes[digest] = make(map[string]bool)
	}
	if e.PrepareVotes[digest][nodeID] {
		return false
	}
	e.PrepareVotes[digest][nodeID] = true
	return true
}

func (e *Engine) addCommitVote(digest, nodeID string) bool {
	if _, ok := e.CommitVotes[digest]; !ok {
		e.CommitVotes[digest] = make(map[string]bool)
	}
	if e.CommitVotes[digest][nodeID] {
		return false
	}
	e.CommitVotes[digest][nodeID] = true
	return true
}

func (e *Engine) garbageCollect(minSequence uint64) {
	// Simple GC: Remove votes for old blocks
	// Ideally we map Digest -> Sequence in a separate map to lookup
	// For now, since this is a prototype, we just clear wildly if maps get too big
	// Or we rely on `commitBlock` to clean up *that* block's votes.

	// Best practice:
	// Only keep votes for View > currentView OR Sequence > stableCheckPoint
}
