package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/jes-labs/inlet/internal/repo/sqlcgen"
	"github.com/jes-labs/inlet/pkg/merkle"
)

// MerkleBatcher orchestrates batch membership, leaf calculation, batch closing,
// and Merkle proof generation (IMPLEMENTATION.md §7, MRK-1, MRK-2).
type MerkleBatcher struct {
	candidateStore MerkleCandidateStore
	txBeginner     MerkleBatchTxBeginner
	log            *slog.Logger
	maxBatchSize   int
}

// MerkleCandidateStore supplies candidate transfers eligible for batching.
type MerkleCandidateStore interface {
	CandidatesForMerkleBatch(ctx context.Context, limit int32) ([]sqlcgen.CandidatesForMerkleBatchRow, error)
}

// NewMerkleBatcher constructs a MerkleBatcher.
func NewMerkleBatcher(cs MerkleCandidateStore, tb MerkleBatchTxBeginner, l *slog.Logger, maxBatchSize int) *MerkleBatcher {
	if maxBatchSize <= 0 {
		maxBatchSize = 100
	}
	return &MerkleBatcher{
		candidateStore: cs,
		txBeginner:     tb,
		log:            l,
		maxBatchSize:   maxBatchSize,
	}
}

// IngestCandidates polls candidate transfers that have reached finality and assigns them to the open batch.
// Returns the number of assigned candidates.
func (b *MerkleBatcher) IngestCandidates(ctx context.Context) (int, error) {
	candidates, err := b.candidateStore.CandidatesForMerkleBatch(ctx, int32(b.maxBatchSize))
	if err != nil {
		return 0, fmt.Errorf("fetch candidates: %w", err)
	}
	if len(candidates) == 0 {
		return 0, nil
	}

	tx, err := b.txBeginner.BeginMerkleBatchTx(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin merkle batch tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	batchID, _, err := tx.GetOrCreateOpenBatch(ctx)
	if err != nil {
		return 0, fmt.Errorf("get or create open batch: %w", err)
	}

	txIDs := make([]string, len(candidates))
	for i, c := range candidates {
		txIDs[i] = c.ID.String()
	}

	if err := tx.AssignCandidatesToBatch(ctx, batchID, txIDs); err != nil {
		return 0, fmt.Errorf("assign candidates: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit batch assignment: %w", err)
	}

	b.log.Info("assigned candidates to merkle batch", "batch_id", batchID, "count", len(candidates))
	return len(candidates), nil
}

// CloseOpenBatch closes the current open batch if it contains members,
// builds the Merkle tree and proofs, and commits the root and proofs atomically.
func (b *MerkleBatcher) CloseOpenBatch(ctx context.Context) (string, string, int, error) {
	tx, err := b.txBeginner.BeginMerkleBatchTx(ctx)
	if err != nil {
		return "", "", 0, fmt.Errorf("begin merkle batch tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	batchID, txCount, err := tx.GetOrCreateOpenBatch(ctx)
	if err != nil {
		return "", "", 0, fmt.Errorf("get open batch: %w", err)
	}

	if txCount == 0 {
		return "", "", 0, nil // Nothing to close
	}

	members, err := tx.GetBatchMembers(ctx, batchID)
	if err != nil {
		return "", "", 0, fmt.Errorf("get batch members: %w", err)
	}

	if len(members) == 0 {
		return "", "", 0, nil
	}

	if len(members) != txCount {
		return "", "", 0, fmt.Errorf("batch %s has %d members but %d are credited to a customer", batchID, txCount, len(members))
	}

	leafHexes := make([]string, len(members))
	salts := make([]string, len(members))
	for i, m := range members {
		salt := make([]byte, 16)
		if _, err := rand.Read(salt); err != nil {
			return "", "", 0, fmt.Errorf("generate salt: %w", err)
		}
		salts[i] = hex.EncodeToString(salt)
		leafHexes[i] = merkle.ComputeLeaf(merkle.LeafFields{
			Chain:       m.ChainName,
			TxHash:      m.TxHash,
			EventIndex:  m.EventIndex,
			FromAddress: m.FromAddress,
			ToAddress:   m.ToAddress,
			AmountRaw:   m.AmountRaw,
			AssetID:     m.AssetID,
			CustomerID:  m.CustomerID,
			Salt:        salts[i],
		})
	}

	root, proofs, err := merkle.BuildTreeAndProofs(leafHexes)
	if err != nil {
		return "", "", 0, fmt.Errorf("build tree: %w", err)
	}

	stored := make(map[string]MerkleProof, len(members))
	for i, m := range members {
		pj, err := json.Marshal(proofs[i])
		if err != nil {
			return "", "", 0, fmt.Errorf("marshal proof for %s: %w", m.ID, err)
		}
		stored[m.ID] = MerkleProof{Path: pj, CustomerID: m.CustomerID, Salt: salts[i]}
	}

	if err := tx.CloseBatch(ctx, batchID, root, stored); err != nil {
		return "", "", 0, fmt.Errorf("close batch: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", "", 0, fmt.Errorf("commit batch close: %w", err)
	}

	b.log.Info("closed merkle batch", "batch_id", batchID, "root", root, "tx_count", len(members))
	return batchID, root, len(members), nil
}
