package network

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"golang.org/x/exp/slog"

	"pbft-core/pkg/core"
)

type Transport interface {
	Broadcast(msg *core.ConsensusMessage) error
	Send(peerURI string, msg *core.ConsensusMessage) error
	Start() error
	Stop() error
	Consumer() <-chan *core.ConsensusMessage
}

type HTTPTransport struct {
	ListenAddr   string
	Peers        []string                    // URIs
	ConsumerChan chan *core.ConsensusMessage // Channel to feed consensus engine
	outboundChan chan outboundMsg            // Channel for broadcasting
	server       *http.Server
	client       *http.Client
}

type outboundMsg struct {
	peerURI string
	msg     *core.ConsensusMessage
}

func NewHTTPTransport(addr string, peers []string) *HTTPTransport {
	t := &HTTPTransport{
		ListenAddr:   addr,
		Peers:        peers,
		ConsumerChan: make(chan *core.ConsensusMessage, 1000),
		outboundChan: make(chan outboundMsg, 1000), // Buffer for outbound
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
	t.startWorkers(10) // 10 workers
	return t
}

func (t *HTTPTransport) startWorkers(count int) {
	for i := 0; i < count; i++ {
		go func() {
			for job := range t.outboundChan {
				if err := t.Send(job.peerURI, job.msg); err != nil {
					slog.Error("Failed to send message", "peer", job.peerURI, "error", err)
				}
			}
		}()
	}
}

func (t *HTTPTransport) Start() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/consensus", t.handleConsensus)
	mux.HandleFunc("/submit", t.handleSubmit)

	t.server = &http.Server{
		Addr:    t.ListenAddr,
		Handler: mux,
	}

	// Start server in goroutine
	go func() {
		slog.Info("Network listening", "addr", t.ListenAddr)
		if err := t.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("HTTP Server failed", "error", err)
		}
	}()
	return nil
}

func (t *HTTPTransport) Stop() error {
	if t.server != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return t.server.Shutdown(ctx)
	}
	return nil
}

func (t *HTTPTransport) handleConsensus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid method", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	var msg core.ConsensusMessage
	if err := json.NewDecoder(r.Body).Decode(&msg); err != nil {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	// Push to channel for processing
	// slog.Debug("Received message", "type", msg.Type, "from", msg.NodeID) // Debug level if needed, using Info for now or conditional
	t.ConsumerChan <- &msg
	w.WriteHeader(http.StatusOK)
}

func (t *HTTPTransport) handleSubmit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Invalid method", http.StatusMethodNotAllowed)
		return
	}
	defer r.Body.Close()

	var txn core.Transaction
	if err := json.NewDecoder(r.Body).Decode(&txn); err != nil {
		http.Error(w, "Bad request", http.StatusBadRequest)
		return
	}

	// Wrap in ConsensusMessage
	msg := &core.ConsensusMessage{
		Type:    core.MsgRequest,
		Request: &txn,
	}

	// Push to channel
	t.ConsumerChan <- msg
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("Transaction Submitted"))
}

func (t *HTTPTransport) Consumer() <-chan *core.ConsensusMessage {
	return t.ConsumerChan
}

func (t *HTTPTransport) Broadcast(msg *core.ConsensusMessage) error {
	for _, peer := range t.Peers {
		select {
		case t.outboundChan <- outboundMsg{peerURI: peer, msg: msg}:
		default:
			slog.Warn("Network busy, dropping msg", "peer", peer)
		}
	}
	return nil
}

func (t *HTTPTransport) Send(peerURI string, msg *core.ConsensusMessage) error {
	data, err := json.Marshal(msg)
	if err != nil {
		return err
	}

	resp, err := t.client.Post(peerURI+"/consensus", "application/json", bytes.NewBuffer(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("remote error: %s", string(body))
	}
	return nil
}
