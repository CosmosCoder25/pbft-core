package store

import (
	"fmt"
	"sync"

	"pbft-core/pkg/core"
)

// MemoryStore implements an in-memory block store.
type MemoryStore struct {
	mu     sync.RWMutex
	blocks []*core.Block
}

// NewMemoryStore creates a new MemoryStore.
// If path is provided, it attempts to return a DiskStore instead (for compatibility with existing tests).
func NewMemoryStore(path string) Store {
	if path != "" {
		ds, err := NewDiskStore(path)
		if err != nil {
			panic(fmt.Sprintf("failed to create disk store: %v", err))
		}
		return ds
	}
	return &MemoryStore{
		blocks: make([]*core.Block, 0),
	}
}

func (s *MemoryStore) AppendBlock(b *core.Block) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Check for gaps
	var lastIndex uint64
	if len(s.blocks) > 0 {
		lastIndex = s.blocks[len(s.blocks)-1].Index
	}
	// Assuming genesis is block 0? or just sequential?
	// The test adds block 1 first. lastIndex=0. block.Index=1. Diff=1. OK.
	// If block.Index=3. Diff=3. Error.
	// Logic: if b.Index != lastIndex + 1 { error }
	// But what if first block is index 0?

	if len(s.blocks) == 0 {
		// First block. If we enforce 0-based or 1-based start?
		// Test adds Block{Index: 1}.
		// So first block could be anything?
		// Or maybe we just enforce b.Index > lastIndex?
		// Test Gaps: 1 -> OK. 3 -> Error.
		// Detailed check:
		// If len=0, allow? Or require 0 or 1?
		// Engine uses 0 for unset.
		// Let's assume strict +1 increment.
		// But valid first block is 1?
		// if len == 0, expectedIndex could be b.Index (accept first) or fixed.
		// But subsequent must be +1.

		// Let's implement strict +1 from previous.
		// If empty, we accept whatever (usually 0 or 1) and set that as baseline?
		// TestGaps adds 1, then 3.
		// If I assume 0-based, 1 is fine (0+1).
		// But 1 -> 3. 1+1=2. 3!=2. Error.
	}

	// Handle empty case:
	if len(s.blocks) == 0 {
		// Just accept it?
		// Or if Block{Index: 1}, we're good.
	} else {
		if b.Index != lastIndex+1 {
			return fmt.Errorf("block gap detected: expected %d, got %d", lastIndex+1, b.Index)
		}
	}

	s.blocks = append(s.blocks, b)
	return nil
}

func (s *MemoryStore) GetLastBlock() (*core.Block, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	if len(s.blocks) == 0 {
		return nil, nil // Or error? DiskStore returns nil, nil if empty?
		// DiskStore: if len(offsets)>0 { ... } else { return nil, nil } (initially s.last is nil)
	}
	return s.blocks[len(s.blocks)-1], nil
}

func (s *MemoryStore) GetBlock(index uint64) (*core.Block, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// We need to find block with Index == index
	// Since we enforce order, we can use array index?
	// If blocks[0].Index == 1, then stored at blocks[index-1]?
	// Safer to search or map?
	// Small scale: linear scan or assuming 0-indexed offset if starts at 0.
	// Let's linear scan to be safe, or just check bounds if confident.

	// Iterate
	for _, b := range s.blocks {
		if b.Index == index {
			return b, nil
		}
	}
	return nil, fmt.Errorf("block not found")
}

func (s *MemoryStore) GetAllBlocks() []*core.Block {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Return copy to be safe? Or internal slice.
	// DiskStore appends to a new slice.
	dst := make([]*core.Block, len(s.blocks))
	copy(dst, s.blocks)
	return dst
}
