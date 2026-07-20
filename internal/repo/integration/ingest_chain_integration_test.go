//go:build integration

package repo_test

import (
	"context"
	"math/big"
	"testing"

	"github.com/jes-labs/inlet/internal/adapters"
	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

// mapBlockForTest mirrors cmd/ingester's mapBlock exactly (unexported there,
// so duplicated here against the same usecase interfaces) — this is what
// proves the real repo.Postgres implementations of MonitoredAccountResolver
// and AssetResolver behave correctly together, not just individually.
func mapBlockForTest(ctx context.Context, accounts usecase.MonitoredAccountResolver, assets usecase.AssetResolver, chainID string, confirmationsRequired, finalityDepth int, block adapters.Block) ([]entity.Transfer, int) {
	blockHeight := block.Height
	blockHash := block.Hash
	var out []entity.Transfer
	skipped := 0

	for _, t := range block.Transfers {
		acctID, err := accounts.MonitoredAccountID(ctx, chainID, t.To)
		if err != nil || acctID == nil {
			skipped++
			continue
		}
		assetID, err := assets.ResolveAsset(ctx, chainID, t.Asset.Symbol, t.Asset.ContractOrIssuer, 7)
		if err != nil {
			continue
		}
		tr := entity.Transfer{
			ChainID: chainID, MonitoredAccountID: *acctID, AssetID: assetID,
			TxHash: t.TxHash, EventIndex: t.EventIndex, OuterTxHash: t.OuterTxHash,
			From: t.From, To: t.To, MemoType: t.MemoType, Memo: t.Memo,
			AmountRaw: t.AmountRaw.String(), BlockHeight: &blockHeight, BlockHash: &blockHash,
		}
		if finalityDepth <= 1 {
			tr.Status, tr.Confirmations = "confirmed", confirmationsRequired
		} else {
			tr.Status = "pending"
		}
		out = append(out, tr)
	}
	return out, skipped
}

func mkAdapterTransfer(to, txHash string, eventIndex int) adapters.Transfer {
	return adapters.Transfer{
		TxHash: txHash, EventIndex: eventIndex,
		From: "GFROM0000000000000000000000000000000000000000000000000000",
		To:   to, Asset: adapters.AssetRef{Symbol: "XLM"},
		AmountRaw: big.NewInt(50000000),
	}
}

// TestIngestChain_UnmonitoredAddress_NeverReachesProcessBlock proves the
// end-to-end behavior: a transfer to an address with no monitored_accounts
// row never becomes a transactions row at all.
func TestIngestChain_UnmonitoredAddress_NeverReachesProcessBlock(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)
	ing := usecase.NewIngest(pg, pg, testLogger())

	block := adapters.Block{Height: 100, Hash: "hash100", Transfers: []adapters.Transfer{
		mkAdapterTransfer("GNOTMONITORED0000000000000000000000000000000000000000000", "unmonitoredtx", 0),
	}}

	transfers, skipped := mapBlockForTest(context.Background(), pg, pg, fx.ChainID, 1, 1, block)
	if skipped != 1 || len(transfers) != 0 {
		t.Fatalf("expected 1 skipped, 0 transfers; got skipped=%d transfers=%d", skipped, len(transfers))
	}

	if err := ing.ProcessBlock(context.Background(), fx.ChainID, 100, "hash100", transfers); err != nil {
		t.Fatalf("ProcessBlock: %v", err)
	}

	var count int
	if err := db.QueryRow(`SELECT count(*) FROM transactions WHERE tx_hash = 'unmonitoredtx'`).Scan(&count); err != nil {
		t.Fatalf("query: %v", err)
	}
	if count != 0 {
		t.Fatalf("expected 0 rows for unmonitored transfer, got %d", count)
	}
}

// TestIngestChain_MonitoredAddress_FullChainToPostgres is the positive
// path: monitored address, known asset -> row lands in transactions with
// the right identity, status, and confirmations (FinalityDepth<=1).
func TestIngestChain_MonitoredAddress_FullChainToPostgres(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)
	ing := usecase.NewIngest(pg, pg, testLogger())

	var monitoredAddr string
	if err := db.QueryRow(`SELECT address FROM monitored_accounts WHERE id = $1`, fx.MonitoredAccountID).Scan(&monitoredAddr); err != nil {
		t.Fatalf("lookup fixture account address: %v", err)
	}

	block := adapters.Block{Height: 200, Hash: "hash200", Transfers: []adapters.Transfer{
		mkAdapterTransfer(monitoredAddr, "monitoredtx", 0),
	}}

	transfers, skipped := mapBlockForTest(context.Background(), pg, pg, fx.ChainID, 1, 1, block)
	if skipped != 0 || len(transfers) != 1 {
		t.Fatalf("expected 0 skipped, 1 transfer; got skipped=%d transfers=%d", skipped, len(transfers))
	}

	if err := ing.ProcessBlock(context.Background(), fx.ChainID, 200, "hash200", transfers); err != nil {
		t.Fatalf("ProcessBlock: %v", err)
	}

	var status string
	var confirmations int
	var assetID string
	if err := db.QueryRow(`
		SELECT status, confirmations, asset_id FROM transactions WHERE tx_hash = 'monitoredtx'`).
		Scan(&status, &confirmations, &assetID); err != nil {
		t.Fatalf("expected a row for the monitored transfer: %v", err)
	}
	if status != "confirmed" || confirmations != 1 {
		t.Fatalf("expected confirmed/1 for FinalityDepth<=1, got status=%s confirmations=%d", status, confirmations)
	}
	if assetID == "" {
		t.Fatal("expected a resolved asset_id")
	}
}

// TestIngestChain_UnknownAsset_AutoProvisionsAndRecords proves ING-5 and
// ING-7 compose correctly: an asset never seen before still results in a
// recorded transfer, against an auto-provisioned (active=false) asset row.
func TestIngestChain_UnknownAsset_AutoProvisionsAndRecords(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)
	ing := usecase.NewIngest(pg, pg, testLogger())

	var monitoredAddr string
	if err := db.QueryRow(`SELECT address FROM monitored_accounts WHERE id = $1`, fx.MonitoredAccountID).Scan(&monitoredAddr); err != nil {
		t.Fatalf("lookup fixture account address: %v", err)
	}

	transfer := mkAdapterTransfer(monitoredAddr, "unknownassettx", 0)
	transfer.Asset = adapters.AssetRef{Symbol: "BRANDNEWCOIN"}
	block := adapters.Block{Height: 300, Hash: "hash300", Transfers: []adapters.Transfer{transfer}}

	transfers, _ := mapBlockForTest(context.Background(), pg, pg, fx.ChainID, 1, 1, block)
	if len(transfers) != 1 {
		t.Fatalf("expected 1 transfer despite unknown asset, got %d", len(transfers))
	}

	if err := ing.ProcessBlock(context.Background(), fx.ChainID, 300, "hash300", transfers); err != nil {
		t.Fatalf("ProcessBlock: %v", err)
	}

	var active bool
	if err := db.QueryRow(`
		SELECT a.active FROM transactions t JOIN assets a ON a.id = t.asset_id
		WHERE t.tx_hash = 'unknownassettx'`).Scan(&active); err != nil {
		t.Fatalf("query: %v", err)
	}
	if active {
		t.Fatal("expected auto-provisioned asset to be active=false")
	}
}

// TestIngestChain_NewMonitoredAccount_PickedUpWithoutRestart is ING-8's
// third acceptance criterion, exercised directly: MonitoredAccountResolver
// must reflect a row inserted AFTER the resolver/adapter were constructed,
// with no restart, no re-init, nothing but a fresh call.
func TestIngestChain_NewMonitoredAccount_PickedUpWithoutRestart(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db) // constructed once, before the new account exists

	newAddr := "GBRANDNEW00000000000000000000000000000000000000000000000"

	// Confirm it's genuinely unmonitored first.
	id, err := pg.MonitoredAccountID(context.Background(), fx.ChainID, newAddr)
	if err != nil {
		t.Fatalf("MonitoredAccountID: %v", err)
	}
	if id != nil {
		t.Fatal("expected nil before the account exists")
	}

	// Simulate ops adding it via the admin surface (ING-8) — same pg
	// instance, no restart, no re-init.
	if _, err := db.Exec(`INSERT INTO monitored_accounts (chain_id, address) VALUES ($1, $2)`, fx.ChainID, newAddr); err != nil {
		t.Fatalf("insert new monitored account: %v", err)
	}

	id, err = pg.MonitoredAccountID(context.Background(), fx.ChainID, newAddr)
	if err != nil {
		t.Fatalf("MonitoredAccountID (after insert): %v", err)
	}
	if id == nil {
		t.Fatal("expected the newly-added account to be picked up without restart")
	}
}

// TestIngestChain_DeactivatedAccount_NoLongerMatches — the mirror case:
// ops deactivating an account (ING-8) must also take effect immediately.
func TestIngestChain_DeactivatedAccount_NoLongerMatches(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)

	var addr string
	if err := db.QueryRow(`SELECT address FROM monitored_accounts WHERE id = $1`, fx.MonitoredAccountID).Scan(&addr); err != nil {
		t.Fatalf("lookup: %v", err)
	}

	id, err := pg.MonitoredAccountID(context.Background(), fx.ChainID, addr)
	if err != nil || id == nil {
		t.Fatalf("expected active match before deactivation, got id=%v err=%v", id, err)
	}

	if _, err := db.Exec(`UPDATE monitored_accounts SET active = false WHERE id = $1`, fx.MonitoredAccountID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	id, err = pg.MonitoredAccountID(context.Background(), fx.ChainID, addr)
	if err != nil {
		t.Fatalf("MonitoredAccountID after deactivation: %v", err)
	}
	if id != nil {
		t.Fatal("expected nil after deactivation")
	}
}
