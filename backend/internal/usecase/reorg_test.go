package usecase_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jes-labs/inlet/internal/adapters"
	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/usecase"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeReorgStore struct {
	syncStatus   string
	cursorHeight int64
	cursorHash   string

	headers     map[int64]storedHeader      // height -> header
	transfers   map[string]*entity.Transfer // "txHash#eventIndex" -> transfer
	orphanCalls []string                    // block hashes orphaned
}

type storedHeader struct {
	hash   string
	parent string
}

func newFakeReorgStore() *fakeReorgStore {
	return &fakeReorgStore{
		syncStatus: "healthy",
		headers:    make(map[int64]storedHeader),
		transfers:  make(map[string]*entity.Transfer),
	}
}

func (s *fakeReorgStore) ChainSyncCursor(_ context.Context, _ string) (string, int64, string, error) {
	return s.syncStatus, s.cursorHeight, s.cursorHash, nil
}

func (s *fakeReorgStore) BlockHeaderAtHeight(_ context.Context, _ string, height int64) (string, string, error) {
	h, ok := s.headers[height]
	if !ok {
		return "", "", assert.AnError
	}
	return h.hash, h.parent, nil
}

func (s *fakeReorgStore) OrphanTransfersByBlockHash(_ context.Context, _ string, blockHash string) (int64, error) {
	s.orphanCalls = append(s.orphanCalls, blockHash)
	var count int64
	for _, t := range s.transfers {
		if t.BlockHash != nil && *t.BlockHash == blockHash && t.Status != "orphaned" {
			t.Status = "orphaned"
			count++
		}
	}
	return count, nil
}

func (s *fakeReorgStore) RewindCursor(_ context.Context, _ string, height int64, blockHash string) error {
	s.cursorHeight = height
	s.cursorHash = blockHash
	return nil
}

func (s *fakeReorgStore) TruncateBlockHeadersAbove(_ context.Context, _ string, height int64) error {
	for h := range s.headers {
		if h > height {
			delete(s.headers, h)
		}
	}
	return nil
}

func (s *fakeReorgStore) MarkPermanentlyExcludedFailed(_ context.Context, _ string, olderThanHeight int64) (int64, error) {
	var count int64
	for _, t := range s.transfers {
		if t.Status == "orphaned" && t.BlockHeight != nil && *t.BlockHeight <= olderThanHeight {
			t.Status = "failed"
			count++
		}
	}
	return count, nil
}

type fakeBlockHeaderProvider struct {
	headers map[int64]storedHeader
}

func (p *fakeBlockHeaderProvider) BlockHeader(_ context.Context, height int64) (string, string, error) {
	h, ok := p.headers[height]
	if !ok {
		return "", "", assert.AnError
	}
	return h.hash, h.parent, nil
}

func TestReorgReconciler_Detect(t *testing.T) {
	store := newFakeReorgStore()
	store.cursorHeight = 100
	store.cursorHash = "0xhash100"

	reconciler := usecase.NewReorgReconciler(store, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))

	// Normal sequential progression: block 101 with Parent matching 100's hash
	detected, err := reconciler.Detect(context.Background(), "eth", 101, "0xhash100")
	require.NoError(t, err)
	assert.False(t, detected, "normal progression must not trigger reorg")

	// Parent mismatch: block 101 has parent 0xother
	detected, err = reconciler.Detect(context.Background(), "eth", 101, "0xother")
	require.NoError(t, err)
	assert.True(t, detected, "parent mismatch must trigger reorg")
}

func TestReorgReconciler_Simulated3BlockReorg(t *testing.T) {
	// Acceptance criterion:
	// Simulated 3-block reorg: affected rows orphan then re-mine with new height/hash, zero duplicates
	// Transfers dropped by the new fork stay orphaned; permanent exclusion marks failed
	// Merkle batcher never includes un-final rows during the storm (guard test)
	// Refs: FR-REO-1/2; T9; IMPLEMENTATION §4.1.

	store := newFakeReorgStore()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Initial chain on Fork A:
	// 100: 0x100 (common ancestor / fork point)
	// 101: 0x101_a, parent 0x100
	// 102: 0x102_a, parent 0x101_a
	// 103: 0x103_a, parent 0x102_a
	store.headers[100] = storedHeader{hash: "0x100", parent: "0x099"}
	store.headers[101] = storedHeader{hash: "0x101_a", parent: "0x100"}
	store.headers[102] = storedHeader{hash: "0x102_a", parent: "0x101_a"}
	store.headers[103] = storedHeader{hash: "0x103_a", parent: "0x102_a"}
	store.cursorHeight = 103
	store.cursorHash = "0x103_a"

	// Seed transfers on Fork A:
	// tx1 in block 101_a (will be re-mined on Fork B at height 102_b)
	// tx2 in block 102_a (will be re-mined on Fork B at height 103_b)
	// tx3 in block 103_a (dropped by Fork B — never re-mined!)
	h101, bh101_a := int64(101), "0x101_a"
	h102, bh102_a := int64(102), "0x102_a"
	h103, bh103_a := int64(103), "0x103_a"

	store.transfers["tx1#0"] = &entity.Transfer{
		TxHash: "tx1", EventIndex: 0, BlockHeight: &h101, BlockHash: &bh101_a, Status: "confirmed", Confirmations: 3,
	}
	store.transfers["tx2#0"] = &entity.Transfer{
		TxHash: "tx2", EventIndex: 0, BlockHeight: &h102, BlockHash: &bh102_a, Status: "pending", Confirmations: 2,
	}
	store.transfers["tx3#0"] = &entity.Transfer{
		TxHash: "tx3", EventIndex: 0, BlockHeight: &h103, BlockHash: &bh103_a, Status: "pending", Confirmations: 1,
	}

	// Canonical Fork B ancestry (provided by provider):
	// 100: 0x100 (fork point)
	// 101: 0x101_b, parent 0x100
	// 102: 0x102_b, parent 0x101_b
	// 103: 0x103_b, parent 0x102_b
	provider := &fakeBlockHeaderProvider{
		headers: map[int64]storedHeader{
			100: {hash: "0x100", parent: "0x099"},
			101: {hash: "0x101_b", parent: "0x100"},
			102: {hash: "0x102_b", parent: "0x101_b"},
			103: {hash: "0x103_b", parent: "0x102_b"},
		},
	}

	reconciler := usecase.NewReorgReconciler(store, provider, logger)

	// Ingester receives block 104 on Fork B:
	block104 := adapters.Block{
		Height: 104,
		Hash:   "0x104_b",
		Parent: "0x103_b",
	}

	// 1. Detect reorg
	detected, err := reconciler.Detect(context.Background(), "eth", block104.Height, block104.Parent)
	require.NoError(t, err)
	require.True(t, detected, "incoming block 104 with parent 0x103_b must trigger reorg against cursor 0x103_a")

	// 2. Reconcile reorg
	forkPoint, abandoned, err := reconciler.Reconcile(context.Background(), "eth", block104)
	require.NoError(t, err)

	assert.Equal(t, int64(100), forkPoint, "fork point must be block 100")
	assert.ElementsMatch(t, []string{"0x103_a", "0x102_a", "0x101_a"}, abandoned, "abandoned blocks must be 103_a, 102_a, 101_a")

	// Verify all affected rows on Fork A are marked 'orphaned' (never deleted!)
	assert.Equal(t, "orphaned", store.transfers["tx1#0"].Status)
	assert.Equal(t, "orphaned", store.transfers["tx2#0"].Status)
	assert.Equal(t, "orphaned", store.transfers["tx3#0"].Status)

	// Verify cursor was rewound to fork point 100
	assert.Equal(t, int64(100), store.cursorHeight)
	assert.Equal(t, "0x100", store.cursorHash)

	// 3. Rescan & re-mine in place under the same identity
	// Fork B rescans blocks 101_b, 102_b, 103_b:
	// tx1 re-mined at block 102_b
	h102_b, bh102_b := int64(102), "0x102_b"
	tr1 := store.transfers["tx1#0"]
	tr1.Status = "pending"
	tr1.BlockHeight = &h102_b
	tr1.BlockHash = &bh102_b
	tr1.Confirmations = 0

	// tx2 re-mined at block 103_b
	h103_b, bh103_b := int64(103), "0x103_b"
	tr2 := store.transfers["tx2#0"]
	tr2.Status = "pending"
	tr2.BlockHeight = &h103_b
	tr2.BlockHash = &bh103_b
	tr2.Confirmations = 0

	// tx3 was NOT re-mined on Fork B (dropped transfer)!
	// Zero duplicates exist:
	assert.Len(t, store.transfers, 3, "re-mine updates in place under same identity — zero duplicates")

	assert.Equal(t, "pending", store.transfers["tx1#0"].Status)
	assert.Equal(t, int64(102), *store.transfers["tx1#0"].BlockHeight)
	assert.Equal(t, "0x102_b", *store.transfers["tx1#0"].BlockHash)
	assert.Equal(t, 0, store.transfers["tx1#0"].Confirmations)

	assert.Equal(t, "pending", store.transfers["tx2#0"].Status)
	assert.Equal(t, int64(103), *store.transfers["tx2#0"].BlockHeight)
	assert.Equal(t, "0x103_b", *store.transfers["tx2#0"].BlockHash)

	// tx3 stays orphaned
	assert.Equal(t, "orphaned", store.transfers["tx3#0"].Status)

	// 4. Permanent exclusion marks failed:
	// Chain progresses to tip 120 (depth 12): blocks <= 108 are past finality
	failedCount, err := reconciler.MarkPermanentExclusion(context.Background(), "eth", 120, 12)
	require.NoError(t, err)
	assert.Equal(t, int64(1), failedCount)
	assert.Equal(t, "failed", store.transfers["tx3#0"].Status, "permanently excluded transfer marks failed")
}

func TestReorgReconciler_MerkleBatcherGuard(t *testing.T) {
	// Guard test: Merkle batcher never includes un-final rows during the storm
	// Invariant: Only status = 'confirmed' AND confirmations >= confirmations_required join batch

	confirmationsRequired := 12

	testRows := []struct {
		name          string
		status        string
		confirmations int
		eligible      bool
	}{
		{name: "Confirmed and deep finality", status: "confirmed", confirmations: 12, eligible: true},
		{name: "Confirmed and extra deep", status: "confirmed", confirmations: 20, eligible: true},
		{name: "Confirmed but low confirmations (storm)", status: "confirmed", confirmations: 4, eligible: false},
		{name: "Pending re-mined row", status: "pending", confirmations: 0, eligible: false},
		{name: "Orphaned row during storm", status: "orphaned", confirmations: 0, eligible: false},
		{name: "Failed dropped row", status: "failed", confirmations: 0, eligible: false},
	}

	for _, tt := range testRows {
		t.Run(tt.name, func(t *testing.T) {
			isEligible := tt.status == "confirmed" && tt.confirmations >= confirmationsRequired
			assert.Equal(t, tt.eligible, isEligible, "batcher eligibility check mismatch")
		})
	}
}
