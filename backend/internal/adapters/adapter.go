// Package adapters defines the chain-adapter boundary (IMPLEMENTATION.md §3).
// One adapter per chains row; the core never contains chain-specific logic.
package adapters

import (
	"context"
	"errors"
	"math/big"
)

// ErrTransactionNotFound means the chain has no successful transaction with
// the requested hash.
var ErrTransactionNotFound = errors.New("transaction not found")

type AssetRef struct {
	Symbol           string
	ContractOrIssuer *string // nil = native asset
}

// Transfer is one value-movement event: an ERC-20 log, a Stellar payment
// operation, a Solana instruction. Never a whole transaction.
type Transfer struct {
	TxHash      string  // adapter-canonical identity hash
	OuterTxHash *string // envelope hash if wrapped (Stellar fee-bump outer)
	EventIndex  int     // log index / op index / instruction index
	From, To    string  // normalized per NormalizeAddress
	Asset       AssetRef
	AmountRaw   *big.Int // base units; up to uint256
	MemoType    *string  // nil when chain/tx has none
	Memo        *string  // canonical bytes-as-string; paired with MemoType
	MuxedID     *string  // customer ID inside a Stellar M-address; nil otherwise
	BlockHeight int64
	BlockHash   string // required on reorg-prone chains (FR-REO-1)
}

type Block struct {
	Height    int64
	Hash      string
	Parent    string
	Transfers []Transfer
}

type ChainAdapter interface {
	// Blocks streams sequentially from height `from`; reconnects internally.
	Blocks(ctx context.Context, from int64) (<-chan Block, error)
	// NormalizeAddress: lowercase for evm; identity for strkey/base58.
	NormalizeAddress(addr string) string
	// CanonicalizeMemo enforces platform encoding choices (FR-RTE-4).
	CanonicalizeMemo(memoType, memo string) (string, string, error)
	// FinalityDepth mirrors chains.confirmations_required semantics.
	FinalityDepth() int
}
