package store

import (
	"os"
	"testing"

	"pbft-core/pkg/core"
)

func TestMemoryStore_Persistence(t *testing.T) {
	tmpFile := "test_ledger.json"
	defer os.Remove(tmpFile)

	s := NewMemoryStore(tmpFile)

	b1 := &core.Block{Index: 1, Hash: "hash1"}
	if err := s.AppendBlock(b1); err != nil {
		t.Fatalf("Failed to append: %v", err)
	}

	// Verify persistence
	s2 := NewMemoryStore(tmpFile)

	// Check if data is loaded
	last, err := s2.GetLastBlock()
	if err != nil {
		t.Fatalf("Failed to get last block from new store: %v", err)
	}
	if last == nil {
		t.Fatal("Expected last block to be present, got nil")
	}
	if last.Index != 1 {
		t.Errorf("Expected index 1, got %d", last.Index)
	}

	var legacyBlock *core.Block
	legacyBlock, _ = s.GetLastBlock()
	if legacyBlock.Index != 1 {
		t.Errorf("Expected index 1, got %d", legacyBlock.Index)
	}
}

func TestMemoryStore_Gaps(t *testing.T) {
	s := NewMemoryStore("")

	b1 := &core.Block{Index: 1}
	_ = s.AppendBlock(b1)

	b3 := &core.Block{Index: 3} // Gap!
	err := s.AppendBlock(b3)
	if err == nil {
		t.Error("Expected error for block gap, got nil")
	}
}
