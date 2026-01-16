package core

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// --- Types ---

// Transaction represents a client request.
type Transaction struct {
	ID        string `json:"id"`
	Payload   []byte `json:"payload"`
	Timestamp int64  `json:"timestamp"`
	Signature []byte `json:"signature"`
	ClientID  string `json:"client_id"`
}

// Block represents a batch of transactions agreed upon.
type Block struct {
	Index     uint64        `json:"index"`
	PrevHash  string        `json:"prev_hash"`
	Hash      string        `json:"hash"`
	Txns      []Transaction `json:"txns"`
	Timestamp int64         `json:"timestamp"`
	Proposer  string        `json:"proposer"`
}

// MessageType defines the PBFT phase.
type MessageType string

const (
	MsgPrePrepare MessageType = "PRE-PREPARE"
	MsgPrepare    MessageType = "PREPARE"
	MsgCommit     MessageType = "COMMIT"
	MsgRequest    MessageType = "REQUEST" // Client request
	MsgViewChange MessageType = "VIEW-CHANGE"
	MsgNewView    MessageType = "NEW-VIEW"
)

// ConsensusMessage is the payload exchanged seamlessly between nodes.
type ConsensusMessage struct {
	Type      MessageType  `json:"type"`
	View      uint64       `json:"view"`
	Sequence  uint64       `json:"sequence"`
	Digest    string       `json:"digest"` // Hash of the block/request
	NodeID    string       `json:"node_id"`
	Signature []byte       `json:"signature"`
	Block     *Block       `json:"block,omitempty"`   // Only present in PrePrepare
	Request   *Transaction `json:"request,omitempty"` // Client request
}

// ViewChangePayload is sent during a view change.
type ViewChangePayload struct {
	View          uint64              `json:"view"`
	NodeID        string              `json:"node_id"`
	LastCommitted uint64              `json:"last_committed"`
	PreparedMsgs  []*ConsensusMessage `json:"prepared_msgs,omitempty"` // PREPARE messages for the new view
	Signature     []byte              `json:"signature"`
}

// --- Helpers ---

func CalculateBlockHash(b *Block) string {
	record := fmt.Sprintf("%d%s%d%s", b.Index, b.PrevHash, b.Timestamp, b.Proposer)
	for _, tx := range b.Txns {
		record += tx.ID
	}
	h := sha256.New()
	h.Write([]byte(record))
	return hex.EncodeToString(h.Sum(nil))
}
