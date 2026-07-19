package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/jes-labs/inlet/internal/entity"
)

func TestProcessBlock_BeginTxError(t *testing.T) {
	wantErr := errors.New("begin boom")
	beginner := &fakeBlockTxBeginner{beginErr: wantErr}
	in := NewIngest(nil, beginner, testLog())

	err := in.ProcessBlock(context.Background(), "chain-1", 1, "hash1", nil)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped %v, got %v", wantErr, err)
	}
}

func TestProcessBlock_RouteErrorAbortsBlock(t *testing.T) {
	wantErr := errors.New("route resolution boom")
	tx := &fakeBlockTx{resolveRouteFunc: func(context.Context, string, *string, *string) (*string, error) {
		return nil, wantErr
	}}
	in := NewIngest(nil, &fakeBlockTxBeginner{tx: tx}, testLog())

	transfers := []entity.Transfer{{ChainID: "chain-1", MonitoredAccountID: "acct-1", TxHash: "tx1", EventIndex: 0}}
	err := in.ProcessBlock(context.Background(), "chain-1", 10, "hash10", transfers)

	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped %v, got %v", wantErr, err)
	}
	if len(tx.insertedTransfers) != 0 {
		t.Fatalf("expected no inserts after route error, got %d", len(tx.insertedTransfers))
	}
	if len(tx.advanceCursorCalls) != 0 {
		t.Fatal("cursor must not advance when the block aborts")
	}
	if tx.committed {
		t.Fatal("must not commit when the block aborts")
	}
	if !tx.rolledBack {
		t.Fatal("expected the deferred Rollback() to fire")
	}
}

func TestProcessBlock_InsertErrorAbortsBlock(t *testing.T) {
	wantErr := errors.New("insert boom")
	tx := &fakeBlockTx{insertErr: wantErr}
	in := NewIngest(nil, &fakeBlockTxBeginner{tx: tx}, testLog())

	transfers := []entity.Transfer{{ChainID: "chain-1", MonitoredAccountID: "acct-1", TxHash: "tx1", EventIndex: 0}}
	err := in.ProcessBlock(context.Background(), "chain-1", 1, "hash1", transfers)

	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped %v, got %v", wantErr, err)
	}
	if tx.committed {
		t.Fatal("must not commit when an insert fails")
	}
	if len(tx.advanceCursorCalls) != 0 {
		t.Fatal("cursor must not advance when an insert fails")
	}
}

func TestProcessBlock_EmptyTransfers_StillAdvancesCursor(t *testing.T) {
	tx := &fakeBlockTx{}
	in := NewIngest(nil, &fakeBlockTxBeginner{tx: tx}, testLog())

	// nil transfers — the common case for a quiet block/ledger with no
	// monitored activity. Sync must still progress.
	if err := in.ProcessBlock(context.Background(), "chain-1", 42, "hash42", nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(tx.advanceCursorCalls) != 1 {
		t.Fatalf("expected exactly 1 AdvanceCursor call, got %d", len(tx.advanceCursorCalls))
	}
	got := tx.advanceCursorCalls[0]
	if got.chainID != "chain-1" || got.height != 42 || got.blockHash != "hash42" {
		t.Fatalf("unexpected AdvanceCursor args: %+v", got)
	}
	if !tx.committed {
		t.Fatal("expected commit on a clean empty block")
	}
}

func TestProcessBlock_DefaultsStatusToPending(t *testing.T) {
	tx := &fakeBlockTx{}
	in := NewIngest(nil, &fakeBlockTxBeginner{tx: tx}, testLog())

	transfer := entity.Transfer{ChainID: "chain-1", MonitoredAccountID: "acct-1", TxHash: "tx1", EventIndex: 0} // Status left zero-value
	if err := in.ProcessBlock(context.Background(), "chain-1", 1, "hash1", []entity.Transfer{transfer}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tx.insertedTransfers) != 1 {
		t.Fatalf("expected 1 insert, got %d", len(tx.insertedTransfers))
	}
	if got := tx.insertedTransfers[0].Status; got != "pending" {
		t.Fatalf("expected default status %q, got %q", "pending", got)
	}
}

func TestProcessBlock_PreservesExplicitStatus(t *testing.T) {
	tx := &fakeBlockTx{}
	in := NewIngest(nil, &fakeBlockTxBeginner{tx: tx}, testLog())

	transfer := entity.Transfer{ChainID: "chain-1", MonitoredAccountID: "acct-1", TxHash: "tx1", EventIndex: 0, Status: "confirmed"}
	if err := in.ProcessBlock(context.Background(), "chain-1", 1, "hash1", []entity.Transfer{transfer}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := tx.insertedTransfers[0].Status; got != "confirmed" {
		t.Fatalf("expected explicit status preserved, got %q", got)
	}
}

func TestProcessBlock_UnroutedTransferStillInserted(t *testing.T) {
	// resolveRouteFunc nil -> fakeBlockTx.ResolveRoute defaults to (nil, nil):
	// no route matched, not an error. Mirrors the integration-level
	// TestProcessBlock_RecordsUnroutedTransfer, but fast/no-DB.
	tx := &fakeBlockTx{}
	in := NewIngest(nil, &fakeBlockTxBeginner{tx: tx}, testLog())

	transfer := entity.Transfer{ChainID: "chain-1", MonitoredAccountID: "acct-1", TxHash: "tx1", EventIndex: 0}
	if err := in.ProcessBlock(context.Background(), "chain-1", 1, "hash1", []entity.Transfer{transfer}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(tx.insertedTransfers) != 1 {
		t.Fatal("expected the unrouted transfer to still be inserted")
	}
	if tx.insertedTransfers[0].DepositRouteID != nil {
		t.Fatalf("expected nil DepositRouteID (unrouted), got %v", *tx.insertedTransfers[0].DepositRouteID)
	}
}

func TestProcessBlock_CommitErrorPropagates(t *testing.T) {
	wantErr := errors.New("commit boom")
	tx := &fakeBlockTx{commitErr: wantErr}
	in := NewIngest(nil, &fakeBlockTxBeginner{tx: tx}, testLog())

	err := in.ProcessBlock(context.Background(), "chain-1", 1, "hash1", nil)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped %v, got %v", wantErr, err)
	}
}
