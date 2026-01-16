package store

import "pbft-core/pkg/core"

// Store defines the interface for block storage.
type Store interface {
	AppendBlock(b *core.Block) error
	GetLastBlock() (*core.Block, error)
	GetBlock(index uint64) (*core.Block, error)
	GetAllBlocks() []*core.Block
}
