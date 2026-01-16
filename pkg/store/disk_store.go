package store

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"pbft-core/pkg/core"
)

// DiskStore implements a persistent block store using a line-delimited JSON file.
type DiskStore struct {
	mu     sync.RWMutex
	path   string
	blocks []*core.Block
}

// NewDiskStore creates a new DiskStore backed by the file at path.
// It loads existing blocks into memory.
func NewDiskStore(path string) (*DiskStore, error) {
	ds := &DiskStore{
		path:   path,
		blocks: make([]*core.Block, 0),
	}

	// Open file for reading to load existing blocks
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open store file: %w", err)
	}
	defer f.Close()

	// Read all blocks
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var b core.Block
		if err := json.Unmarshal(line, &b); err != nil {
			return nil, fmt.Errorf("failed to parse block from store: %w", err)
		}
		ds.blocks = append(ds.blocks, &b)
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read store file: %w", err)
	}

	return ds, nil
}

// AppendBlock adds a block to the store and persists it to disk.
func (s *DiskStore) AppendBlock(b *core.Block) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Validation (Basic consistency check)
	var lastIndex uint64
	if len(s.blocks) > 0 {
		lastIndex = s.blocks[len(s.blocks)-1].Index
	}

	// Perform gap check same as MemoryStore logic
	if len(s.blocks) > 0 {
		if b.Index != lastIndex+1 {
			return fmt.Errorf("block gap detected: expected %d, got %d", lastIndex+1, b.Index)
		}
	}

	// Persist to disk
	f, err := os.OpenFile(s.path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0644)
	if err != nil {
		return fmt.Errorf("failed to open file for appending: %w", err)
	}
	defer f.Close()

	data, err := json.Marshal(b)
	if err != nil {
		return fmt.Errorf("failed to marshal block: %w", err)
	}

	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("failed to write block to file: %w", err)
	}
	if _, err := f.WriteString("\n"); err != nil {
		return fmt.Errorf("failed to write newline: %w", err)
	}

	// Update memory
	s.blocks = append(s.blocks, b)

	return nil
}

// GetLastBlock returns the most recent block.
func (s *DiskStore) GetLastBlock() (*core.Block, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.blocks) == 0 {
		return nil, nil // Return nil if empty
	}
	return s.blocks[len(s.blocks)-1], nil
}

// GetBlock returns a block by index.
func (s *DiskStore) GetBlock(index uint64) (*core.Block, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, b := range s.blocks {
		if b.Index == index {
			return b, nil
		}
	}
	return nil, fmt.Errorf("block not found")
}

// GetAllBlocks returns all blocks in the store.
func (s *DiskStore) GetAllBlocks() []*core.Block {
	s.mu.RLock()
	defer s.mu.RUnlock()
	dst := make([]*core.Block, len(s.blocks))
	copy(dst, s.blocks)
	return dst
}
