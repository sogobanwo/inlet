package usecase_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/jes-labs/inlet/internal/repo/sqlcgen"
	"github.com/jes-labs/inlet/internal/usecase"
	"github.com/jes-labs/inlet/pkg/merkle"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// In-memory fake implementation of MerkleCandidateStore and MerkleBatchTxBeginner
type mockMerkleDB struct {
	candidates    []sqlcgen.CandidatesForMerkleBatchRow
	batches       map[string]*sqlcgen.MerkleBatch
	txBatchMap    map[string]string // tx_id -> batch_id
	proofs        map[string]usecase.MerkleProof
	wallets       map[string][]uuid.UUID    // batch_id -> wallet_ids
	endpoints     map[uuid.UUID][]uuid.UUID // wallet_id -> endpoint_ids
	webhookEvents []sqlcgen.InsertBatchWebhookEventParams
	currentOpenID string
}

func newMockMerkleDB() *mockMerkleDB {
	return &mockMerkleDB{
		batches:       make(map[string]*sqlcgen.MerkleBatch),
		txBatchMap:    make(map[string]string),
		proofs:        make(map[string]usecase.MerkleProof),
		wallets:       make(map[string][]uuid.UUID),
		endpoints:     make(map[uuid.UUID][]uuid.UUID),
		webhookEvents: make([]sqlcgen.InsertBatchWebhookEventParams, 0),
	}
}

func (m *mockMerkleDB) CandidatesForMerkleBatch(ctx context.Context, limit int32) ([]sqlcgen.CandidatesForMerkleBatchRow, error) {
	var result []sqlcgen.CandidatesForMerkleBatchRow
	for _, c := range m.candidates {
		if _, batched := m.txBatchMap[c.ID.String()]; !batched {
			result = append(result, c)
			if int32(len(result)) >= limit {
				break
			}
		}
	}
	return result, nil
}

func (m *mockMerkleDB) BeginMerkleBatchTx(ctx context.Context) (usecase.MerkleBatchTx, error) {
	return &mockMerkleTx{db: m}, nil
}

type mockMerkleTx struct {
	db *mockMerkleDB
}

func (tx *mockMerkleTx) Commit() error   { return nil }
func (tx *mockMerkleTx) Rollback() error { return nil }

func (tx *mockMerkleTx) GetOrCreateOpenBatch(ctx context.Context) (string, int, error) {
	if tx.db.currentOpenID != "" {
		b := tx.db.batches[tx.db.currentOpenID]
		if b.Status == "open" {
			return b.ID.String(), int(b.TxCount), nil
		}
	}

	newID := uuid.New()
	tx.db.currentOpenID = newID.String()
	tx.db.batches[newID.String()] = &sqlcgen.MerkleBatch{
		ID:      newID,
		Status:  "open",
		TxCount: 0,
	}
	return newID.String(), 0, nil
}

func (tx *mockMerkleTx) AssignCandidatesToBatch(ctx context.Context, batchID string, txIDs []string) error {
	b, ok := tx.db.batches[batchID]
	if !ok {
		return fmt.Errorf("batch %s not found", batchID)
	}
	for _, id := range txIDs {
		tx.db.txBatchMap[id] = batchID
	}
	b.TxCount += int32(len(txIDs))
	return nil
}

func (tx *mockMerkleTx) GetBatchMembers(ctx context.Context, batchID string) ([]usecase.MerkleMember, error) {
	var members []usecase.MerkleMember
	for _, c := range tx.db.candidates {
		if tx.db.txBatchMap[c.ID.String()] == batchID {
			members = append(members, usecase.MerkleMember{
				ID:          c.ID.String(),
				ChainID:     c.ChainID.String(),
				ChainName:   c.ChainName,
				TxHash:      c.TxHash,
				EventIndex:  int(c.EventIndex),
				FromAddress: c.FromAddress,
				ToAddress:   c.ToAddress,
				AmountRaw:   c.AmountRaw,
				AssetID:     c.AssetID.String(),
				CustomerID:  "wallet-of-" + c.TxHash,
			})
		}
	}
	return members, nil
}

func (tx *mockMerkleTx) CloseBatch(ctx context.Context, batchID string, root string, proofs map[string]usecase.MerkleProof) error {
	b, ok := tx.db.batches[batchID]
	if !ok {
		return fmt.Errorf("batch %s not found", batchID)
	}
	if b.Status != "open" {
		return fmt.Errorf("batch is not open")
	}
	if root == "" {
		return fmt.Errorf("cannot close without merkle_root (T5 constraint)")
	}
	b.Status = "closed"
	b.MerkleRoot = sql.NullString{String: root, Valid: true}
	for k, v := range proofs {
		tx.db.proofs[k] = v
	}
	if tx.db.currentOpenID == batchID {
		tx.db.currentOpenID = ""
	}
	return nil
}

func (tx *mockMerkleTx) AnchorBatch(ctx context.Context, batchID string, anchorChainID string, receipt usecase.AnchorReceipt) error {
	b, ok := tx.db.batches[batchID]
	if !ok {
		return fmt.Errorf("batch %s not found", batchID)
	}
	if b.Status != "closed" {
		return fmt.Errorf("only closed batch can be anchored")
	}
	cUUID, err := uuid.Parse(anchorChainID)
	if err != nil {
		return err
	}
	b.Status = "anchored"
	b.AnchorChainID = uuid.NullUUID{UUID: cUUID, Valid: true}
	b.AnchorTxHash = sql.NullString{String: receipt.TxHash, Valid: true}
	return nil
}

func (tx *mockMerkleTx) EnqueueBatchSettledWebhooks(ctx context.Context, batchID string) error {
	bUUID := uuid.MustParse(batchID)
	wIDs := tx.db.wallets[batchID]
	seen := make(map[uuid.UUID]bool)
	for _, wID := range wIDs {
		eps := tx.db.endpoints[wID]
		for _, ep := range eps {
			if seen[ep] {
				continue
			}
			seen[ep] = true
			tx.db.webhookEvents = append(tx.db.webhookEvents, sqlcgen.InsertBatchWebhookEventParams{
				WebhookEndpointID: ep,
				MerkleBatchID:     uuid.NullUUID{UUID: bUUID, Valid: true},
				EventType:         "batch.settled",
				Payload:           json.RawMessage(`{"demo":true}`),
			})
		}
	}
	return nil
}

// Mock Anchor Chain Client
type mockAnchorClient struct {
	submittedRoot string
	txHash        string
}

func (m *mockAnchorClient) AnchorRoot(ctx context.Context, merkleRootHex string, _ int) (usecase.AnchorReceipt, error) {
	m.submittedRoot = merkleRootHex
	return usecase.AnchorReceipt{TxHash: m.txHash}, nil
}

// Acceptance criteria: Close without root impossible (T5 live); tx_count matches membership
func TestMerkleBatcher_LifecycleAndProofRoundTrip(t *testing.T) {
	db := newMockMerkleDB()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Setup 3 confirmed candidate transfers matching the SDK fixtures
	chainID := uuid.New()
	assetID := uuid.New()

	c0 := sqlcgen.CandidatesForMerkleBatchRow{
		ID:            uuid.New(),
		ChainID:       chainID,
		ChainName:     "stellar",
		TxHash:        "innerhash01",
		EventIndex:    0,
		FromAddress:   "GAAA",
		ToAddress:     "GBBB",
		AmountRaw:     "10000000",
		AssetID:       assetID,
		Status:        "confirmed",
		Confirmations: 1,
	}

	c1 := sqlcgen.CandidatesForMerkleBatchRow{
		ID:            uuid.New(),
		ChainID:       chainID,
		ChainName:     "stellar",
		TxHash:        "innerhash02",
		EventIndex:    0,
		FromAddress:   "GCCC",
		ToAddress:     "GDDD",
		AmountRaw:     "20000000",
		AssetID:       assetID,
		Status:        "confirmed",
		Confirmations: 1,
	}

	c2 := sqlcgen.CandidatesForMerkleBatchRow{
		ID:            uuid.New(),
		ChainID:       chainID,
		ChainName:     "stellar",
		TxHash:        "innerhash03",
		EventIndex:    0,
		FromAddress:   "GEEE",
		ToAddress:     "GFFF",
		AmountRaw:     "30000000",
		AssetID:       assetID,
		Status:        "confirmed",
		Confirmations: 1,
	}

	db.candidates = []sqlcgen.CandidatesForMerkleBatchRow{c0, c1, c2}

	batcher := usecase.NewMerkleBatcher(db, db, logger, 100)

	// 1. Ingest candidates
	assigned, err := batcher.IngestCandidates(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 3, assigned)

	// Verify membership
	openBatchID := db.currentOpenID
	require.NotEmpty(t, openBatchID)
	assert.Equal(t, int32(3), db.batches[openBatchID].TxCount)

	// 2. Close batch
	batchID, root, count, err := batcher.CloseOpenBatch(context.Background())
	require.NoError(t, err)
	assert.Equal(t, openBatchID, batchID)
	assert.Equal(t, 3, count)
	assert.NotEmpty(t, root)

	// Check batch status flipped to closed
	closedBatch := db.batches[batchID]
	assert.Equal(t, "closed", closedBatch.Status)
	assert.Equal(t, root, closedBatch.MerkleRoot.String)
	assert.Equal(t, int32(3), closedBatch.TxCount)

	// 3. Acceptance criteria (MRK-2): Every batch member gets exactly one proof;
	// and verify proof against stored root for 100% of the batch.
	assert.Len(t, db.proofs, 3)
	salts := map[string]bool{}

	for _, c := range []sqlcgen.CandidatesForMerkleBatchRow{c0, c1, c2} {
		proof, ok := db.proofs[c.ID.String()]
		require.True(t, ok, "member %s must have proof", c.ID.String())

		var proofPath []merkle.ProofPathEntry
		err := json.Unmarshal(proof.Path, &proofPath)
		require.NoError(t, err)

		fields := merkle.LeafFields{
			Chain:       c.ChainName,
			TxHash:      c.TxHash,
			EventIndex:  int(c.EventIndex),
			FromAddress: c.FromAddress,
			ToAddress:   c.ToAddress,
			AmountRaw:   c.AmountRaw,
			AssetID:     c.AssetID.String(),
			CustomerID:  "wallet-of-" + c.TxHash,
			Salt:        proof.Salt,
		}
		assert.Len(t, proof.Salt, 32)
		assert.False(t, salts[proof.Salt], "every deposit has its own salt")
		salts[proof.Salt] = true

		verified, err := merkle.VerifyTransferProof(fields, proofPath, root)
		require.NoError(t, err)
		assert.True(t, verified, "proof for transfer %s must verify against root", c.ID.String())
	}

	// 4. Anchor batch (MRK-3)
	anchorChainID := uuid.New().String()
	mockClient := &mockAnchorClient{txHash: "stellar_tx_hash_abc"}
	anchorer := usecase.NewAnchorer(db, mockClient, anchorChainID, logger)

	walletID := uuid.New()
	endpointID := uuid.New()
	db.wallets[batchID] = []uuid.UUID{walletID}
	db.endpoints[walletID] = []uuid.UUID{endpointID}

	receipt, err := anchorer.AnchorBatch(context.Background(), usecase.ClosedBatch{ID: batchID, Root: root, TxCount: count})
	require.NoError(t, err)
	assert.Equal(t, "stellar_tx_hash_abc", receipt.TxHash)
	assert.Equal(t, root, mockClient.submittedRoot)

	// Verify anchored state
	assert.Equal(t, "anchored", closedBatch.Status)
	assert.Equal(t, "stellar_tx_hash_abc", closedBatch.AnchorTxHash.String)
	assert.Equal(t, anchorChainID, closedBatch.AnchorChainID.UUID.String())

	// Verify batch.settled webhook enqueued
	require.Len(t, db.webhookEvents, 1)
	assert.Equal(t, "batch.settled", db.webhookEvents[0].EventType)
	assert.Equal(t, endpointID, db.webhookEvents[0].WebhookEndpointID)
	assert.Equal(t, batchID, db.webhookEvents[0].MerkleBatchID.UUID.String())
}
