package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"testing"

	"github.com/jes-labs/inlet/internal/adapters"
)

type fakeAccounts struct {
	byAddress map[string]string // address -> account id
	err       error
}

func (f *fakeAccounts) MonitoredAccountID(_ context.Context, _, address string) (*string, error) {
	if f.err != nil {
		return nil, f.err
	}
	if id, ok := f.byAddress[address]; ok {
		return &id, nil
	}
	return nil, nil
}

type fakeAssets struct {
	id  string
	err error
}

func (f *fakeAssets) ResolveAsset(_ context.Context, _, _ string, _ *string, _ int) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.id, nil
}

func testLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func mkAdapterTransfer(to, txHash string) adapters.Transfer {
	return adapters.Transfer{
		TxHash:    txHash,
		From:      "GFROM0000000000000000000000000000000000000000000000000000",
		To:        to,
		Asset:     adapters.AssetRef{Symbol: "XLM"},
		AmountRaw: big.NewInt(100000000),
	}
}

func TestMapBlock_UnmonitoredAddress_SkippedNotError(t *testing.T) {
	accounts := &fakeAccounts{byAddress: map[string]string{}} // nothing monitored
	assets := &fakeAssets{id: "asset-1"}
	block := adapters.Block{Height: 10, Hash: "hash10", Transfers: []adapters.Transfer{
		mkAdapterTransfer("GUNMONITORED0000000000000000000000000000000000000000000", "tx1"),
	}}

	transfers, skipped := mapBlock(context.Background(), accounts, assets, testLog(), "chain-1", 1, 1, block)

	if len(transfers) != 0 {
		t.Fatalf("expected 0 transfers, got %d", len(transfers))
	}
	if skipped != 1 {
		t.Fatalf("expected 1 skipped, got %d", skipped)
	}
}

func TestMapBlock_MonitoredAddress_Included(t *testing.T) {
	accounts := &fakeAccounts{byAddress: map[string]string{"GMONITORED": "acct-1"}}
	assets := &fakeAssets{id: "asset-1"}
	block := adapters.Block{Height: 10, Hash: "hash10", Transfers: []adapters.Transfer{
		mkAdapterTransfer("GMONITORED", "tx1"),
	}}

	transfers, skipped := mapBlock(context.Background(), accounts, assets, testLog(), "chain-1", 1, 1, block)

	if skipped != 0 {
		t.Fatalf("expected 0 skipped, got %d", skipped)
	}
	if len(transfers) != 1 {
		t.Fatalf("expected 1 transfer, got %d", len(transfers))
	}
	got := transfers[0]
	if got.MonitoredAccountID != "acct-1" || got.AssetID != "asset-1" {
		t.Fatalf("unexpected mapping: %+v", got)
	}
	if got.ChainID != "chain-1" || got.TxHash != "tx1" {
		t.Fatalf("unexpected identity fields: %+v", got)
	}
}

func TestMapBlock_FinalityDepthOne_InsertsConfirmedWithConfirmations(t *testing.T) {
	accounts := &fakeAccounts{byAddress: map[string]string{"GMONITORED": "acct-1"}}
	assets := &fakeAssets{id: "asset-1"}
	block := adapters.Block{Height: 10, Hash: "hash10", Transfers: []adapters.Transfer{
		mkAdapterTransfer("GMONITORED", "tx1"),
	}}

	transfers, _ := mapBlock(context.Background(), accounts, assets, testLog(), "chain-1", 3, 1, block)

	if len(transfers) != 1 {
		t.Fatalf("expected 1 transfer, got %d", len(transfers))
	}
	if transfers[0].Status != "confirmed" {
		t.Fatalf("expected status confirmed for FinalityDepth<=1, got %s", transfers[0].Status)
	}
	if transfers[0].Confirmations != 3 {
		t.Fatalf("expected confirmations=confirmationsRequired (3), got %d", transfers[0].Confirmations)
	}
}

func TestMapBlock_FinalityDepthGreaterThanOne_InsertsPending(t *testing.T) {
	accounts := &fakeAccounts{byAddress: map[string]string{"GMONITORED": "acct-1"}}
	assets := &fakeAssets{id: "asset-1"}
	block := adapters.Block{Height: 10, Hash: "hash10", Transfers: []adapters.Transfer{
		mkAdapterTransfer("GMONITORED", "tx1"),
	}}

	transfers, _ := mapBlock(context.Background(), accounts, assets, testLog(), "chain-1", 3, 12, block)

	if transfers[0].Status != "pending" {
		t.Fatalf("expected status pending for FinalityDepth>1, got %s", transfers[0].Status)
	}
	if transfers[0].Confirmations != 0 {
		t.Fatalf("expected confirmations=0 for pending, got %d", transfers[0].Confirmations)
	}
}

func TestMapBlock_AccountLookupError_SkipsTransferNotCrash(t *testing.T) {
	accounts := &fakeAccounts{err: errors.New("db boom")}
	assets := &fakeAssets{id: "asset-1"}
	block := adapters.Block{Height: 10, Hash: "hash10", Transfers: []adapters.Transfer{
		mkAdapterTransfer("GMONITORED", "tx1"),
	}}

	transfers, skipped := mapBlock(context.Background(), accounts, assets, testLog(), "chain-1", 1, 1, block)

	if len(transfers) != 0 {
		t.Fatalf("expected 0 transfers on account lookup error, got %d", len(transfers))
	}
	if skipped != 0 {
		t.Fatalf("a lookup error is not the same as 'unmonitored' — expected skipped=0, got %d", skipped)
	}
}

func TestMapBlock_AssetResolveError_SkipsTransferNotCrash(t *testing.T) {
	accounts := &fakeAccounts{byAddress: map[string]string{"GMONITORED": "acct-1"}}
	assets := &fakeAssets{err: errors.New("db boom")}
	block := adapters.Block{Height: 10, Hash: "hash10", Transfers: []adapters.Transfer{
		mkAdapterTransfer("GMONITORED", "tx1"),
	}}

	transfers, _ := mapBlock(context.Background(), accounts, assets, testLog(), "chain-1", 1, 1, block)

	if len(transfers) != 0 {
		t.Fatalf("expected 0 transfers on asset resolve error, got %d", len(transfers))
	}
}

func TestMapBlock_EmptyBlock_ReturnsEmpty(t *testing.T) {
	accounts := &fakeAccounts{byAddress: map[string]string{}}
	assets := &fakeAssets{id: "asset-1"}
	block := adapters.Block{Height: 10, Hash: "hash10"}

	transfers, skipped := mapBlock(context.Background(), accounts, assets, testLog(), "chain-1", 1, 1, block)

	if len(transfers) != 0 || skipped != 0 {
		t.Fatalf("expected empty result for empty block, got transfers=%d skipped=%d", len(transfers), skipped)
	}
}
