package usecase

import (
	"context"
	"errors"
	"math/big"
	"testing"

	"github.com/jes-labs/inlet/internal/adapters"
)

type fakeAccountResolver struct {
	byAddress map[string]string
	err       error
}

func (f *fakeAccountResolver) MonitoredAccountID(_ context.Context, _, address string) (*string, error) {
	if f.err != nil {
		return nil, f.err
	}
	if id, ok := f.byAddress[address]; ok {
		return &id, nil
	}
	return nil, nil
}

type fakeAssetResolver struct {
	id  string
	err error
}

func (f *fakeAssetResolver) ResolveAsset(context.Context, string, string, *string, int) (string, error) {
	return f.id, f.err
}

func adapterTransfer(to, txHash string) adapters.Transfer {
	return adapters.Transfer{
		TxHash: txHash, From: "GFROM", To: to,
		Asset: adapters.AssetRef{Symbol: "XLM"}, AmountRaw: big.NewInt(100000000),
	}
}

func mapperFor(accounts *fakeAccountResolver, assets *fakeAssetResolver, confirmations, finalityDepth int) *TransferMapper {
	return NewTransferMapper(accounts, assets, "chain-1", confirmations, finalityDepth, 7)
}

func TestTransferMapper_UnmonitoredAddressIsSkippedNotAnError(t *testing.T) {
	m := mapperFor(&fakeAccountResolver{}, &fakeAssetResolver{id: "asset-1"}, 1, 1)
	got, skipped, err := m.MapBlock(context.Background(), adapters.Block{Height: 10, Hash: "h", Transfers: []adapters.Transfer{adapterTransfer("GOTHER", "tx1")}})
	if err != nil || len(got) != 0 || skipped != 1 {
		t.Fatalf("expected 0 transfers, 1 skipped, no error; got %d, %d, %v", len(got), skipped, err)
	}
}

func TestTransferMapper_MonitoredAddressMapsFields(t *testing.T) {
	m := mapperFor(&fakeAccountResolver{byAddress: map[string]string{"GMON": "acct-1"}}, &fakeAssetResolver{id: "asset-1"}, 1, 1)
	got, skipped, err := m.MapBlock(context.Background(), adapters.Block{Height: 10, Hash: "h10", Transfers: []adapters.Transfer{adapterTransfer("GMON", "tx1")}})
	if err != nil || skipped != 0 || len(got) != 1 {
		t.Fatalf("unexpected result: %d transfers, %d skipped, %v", len(got), skipped, err)
	}
	if g := got[0]; g.MonitoredAccountID != "acct-1" || g.AssetID != "asset-1" || g.ChainID != "chain-1" || g.TxHash != "tx1" || g.AmountRaw != "100000000" {
		t.Fatalf("unexpected mapping: %+v", g)
	}
}

func TestTransferMapper_FinalityDepthDecidesInitialStatus(t *testing.T) {
	accounts := &fakeAccountResolver{byAddress: map[string]string{"GMON": "acct-1"}}
	block := adapters.Block{Height: 10, Hash: "h", Transfers: []adapters.Transfer{adapterTransfer("GMON", "tx1")}}

	final, _, _ := mapperFor(accounts, &fakeAssetResolver{id: "a"}, 3, 1).MapBlock(context.Background(), block)
	if final[0].Status != "confirmed" || final[0].Confirmations != 3 {
		t.Fatalf("expected confirmed/3 for finality depth 1, got %s/%d", final[0].Status, final[0].Confirmations)
	}
	pending, _, _ := mapperFor(accounts, &fakeAssetResolver{id: "a"}, 3, 12).MapBlock(context.Background(), block)
	if pending[0].Status != "pending" || pending[0].Confirmations != 0 {
		t.Fatalf("expected pending/0 for finality depth 12, got %s/%d", pending[0].Status, pending[0].Confirmations)
	}
}

// A lookup failure must fail the whole block. Dropping the transfer and
// committing the rest would advance the cursor past a missed deposit.
func TestTransferMapper_AccountLookupErrorFailsTheBlock(t *testing.T) {
	boom := errors.New("db boom")
	m := mapperFor(&fakeAccountResolver{err: boom}, &fakeAssetResolver{id: "a"}, 1, 1)
	got, _, err := m.MapBlock(context.Background(), adapters.Block{Height: 10, Transfers: []adapters.Transfer{adapterTransfer("GMON", "tx1")}})
	if !errors.Is(err, boom) || got != nil {
		t.Fatalf("expected the block to fail with %v and no partial result, got %v / %v", boom, got, err)
	}
}

func TestTransferMapper_AssetResolveErrorFailsTheBlock(t *testing.T) {
	boom := errors.New("asset boom")
	m := mapperFor(&fakeAccountResolver{byAddress: map[string]string{"GMON": "acct-1"}}, &fakeAssetResolver{err: boom}, 1, 1)
	got, _, err := m.MapBlock(context.Background(), adapters.Block{Height: 10, Transfers: []adapters.Transfer{adapterTransfer("GMON", "tx1")}})
	if !errors.Is(err, boom) || got != nil {
		t.Fatalf("expected the block to fail with %v, got %v / %v", boom, got, err)
	}
}

func TestTransferMapper_MissingAmountFailsTheBlock(t *testing.T) {
	m := mapperFor(&fakeAccountResolver{byAddress: map[string]string{"GMON": "acct-1"}}, &fakeAssetResolver{id: "a"}, 1, 1)
	tr := adapterTransfer("GMON", "tx1")
	tr.AmountRaw = nil
	if _, _, err := m.MapBlock(context.Background(), adapters.Block{Height: 10, Transfers: []adapters.Transfer{tr}}); err == nil {
		t.Fatal("expected an error for a transfer with no amount")
	}
}

func TestTransferMapper_EmptyBlock(t *testing.T) {
	m := mapperFor(&fakeAccountResolver{}, &fakeAssetResolver{}, 1, 1)
	got, skipped, err := m.MapBlock(context.Background(), adapters.Block{Height: 10, Hash: "h"})
	if err != nil || len(got) != 0 || skipped != 0 {
		t.Fatalf("expected an empty result, got %d / %d / %v", len(got), skipped, err)
	}
}
