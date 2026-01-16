package network

import (
	"fmt"
	"pbft-core/pkg/core"
)

type MockTransport struct {
	ID           string
	Peers        map[string]*MockTransport // Map nodeID -> Peer Transport
	ConsumerChan chan *core.ConsensusMessage
	Hooks        map[string]func(*core.ConsensusMessage) bool // Hook per message type, return false to drop
	DropRate     float64                                      // 0.0 to 1.0 probability to drop
}

func NewMockTransport(id string) *MockTransport {
	return &MockTransport{
		ID:           id,
		Peers:        make(map[string]*MockTransport),
		ConsumerChan: make(chan *core.ConsensusMessage, 100),
		Hooks:        make(map[string]func(*core.ConsensusMessage) bool),
	}
}

func (m *MockTransport) Connect(peer *MockTransport) {
	m.Peers[peer.ID] = peer
}

func (m *MockTransport) Broadcast(msg *core.ConsensusMessage) error {
	// Hook check
	if h, ok := m.Hooks[string(msg.Type)]; ok {
		if !h(msg) {
			return nil // Hook dropped the message
		}
	}

	for _, peer := range m.Peers {
		// Drop simulation
		if m.DropRate > 0 {
			// Random drop logic would go here, but for deterministic
			// tests we might want a deterministic dropper, relying on hooks instead?
			// For this task, let's keep it simple: if Hook returns false, we drop.
			// Implementing a simple global drop rate for "chaos" testing can be useful,
			// but integration tests usually prefer deterministic failures.
		}

		go func(p *MockTransport) {
			p.ConsumerChan <- msg
		}(peer)
	}
	return nil
}

func (m *MockTransport) Send(peerURI string, msg *core.ConsensusMessage) error {
	// Hook check
	if h, ok := m.Hooks[string(msg.Type)]; ok {
		if !h(msg) {
			return nil
		}
	}

	if peer, ok := m.Peers[peerURI]; ok {
		go func() {
			peer.ConsumerChan <- msg
		}()
		return nil
	}
	return fmt.Errorf("peer not found: %s", peerURI)
}

func (m *MockTransport) Start() error {
	return nil
}

func (m *MockTransport) Stop() error {
	return nil
}

func (m *MockTransport) Consumer() <-chan *core.ConsensusMessage {
	return m.ConsumerChan
}

// SetHook allows intercepting messages. Return false to drop the message.
func (m *MockTransport) SetHook(msgType string, hook func(*core.ConsensusMessage) bool) {
	m.Hooks[msgType] = hook
}
