//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"sync"
	"testing"

	"github.com/jes-labs/inlet/internal/repo"
)

func stellarChainID(t *testing.T, db *sql.DB) string {
	t.Helper()
	var id string
	if err := db.QueryRow(`SELECT id FROM chains WHERE name = 'stellar'`).Scan(&id); err != nil {
		t.Fatalf("lookup seeded stellar chain: %v", err)
	}
	return id
}

// TestResolveAsset_SeededXLM_ResolvesExistingActiveRow proves the migration
// seed (000006) is actually reachable through ResolveAsset, not just present
// in the table — and that resolving it doesn't disturb its active=true state.
func TestResolveAsset_SeededXLM_ResolvesExistingActiveRow(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	stellarID := stellarChainID(t, db)

	assetID, err := pg.ResolveAsset(context.Background(), stellarID, "XLM", nil, 7)
	if err != nil {
		t.Fatalf("ResolveAsset: %v", err)
	}

	var active bool
	var decimals int
	if err := db.QueryRow(`SELECT active, decimals FROM assets WHERE id = $1`, assetID).Scan(&active, &decimals); err != nil {
		t.Fatalf("query resolved asset: %v", err)
	}
	if !active {
		t.Fatal("expected seeded XLM to remain active=true after resolve")
	}
	if decimals != 7 {
		t.Fatalf("expected decimals 7, got %d", decimals)
	}
}

// TestResolveAsset_SeededUSDC_ResolvesExistingActiveRow — same as above, for
// the issued (non-native) seed row, proving contract_or_issuer matching works.
func TestResolveAsset_SeededUSDC_ResolvesExistingActiveRow(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	stellarID := stellarChainID(t, db)
	issuer := "GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN"

	assetID, err := pg.ResolveAsset(context.Background(), stellarID, "USDC", &issuer, 7)
	if err != nil {
		t.Fatalf("ResolveAsset: %v", err)
	}

	var active bool
	if err := db.QueryRow(`SELECT active FROM assets WHERE id = $1`, assetID).Scan(&active); err != nil {
		t.Fatalf("query resolved asset: %v", err)
	}
	if !active {
		t.Fatal("expected seeded USDC to remain active=true after resolve")
	}
}

// TestResolveAsset_UnknownAsset_AutoProvisionsInactive is the core ING-7
// "record-and-flag" behavior: an asset never seen before gets a real row
// (so a transfer can be recorded at all, per transactions.asset_id's
// NOT NULL FK), flagged active=false for ops review.
func TestResolveAsset_UnknownAsset_AutoProvisionsInactive(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	fx := seedFixture(t, db, false, nil, nil) // fresh chain, not the real 'stellar' row

	assetID, err := pg.ResolveAsset(context.Background(), fx.ChainID, "SCAMCOIN", nil, 7)
	if err != nil {
		t.Fatalf("ResolveAsset: %v", err)
	}

	var active bool
	var decimals int
	if err := db.QueryRow(`SELECT active, decimals FROM assets WHERE id = $1`, assetID).Scan(&active, &decimals); err != nil {
		t.Fatalf("query auto-provisioned asset: %v", err)
	}
	if active {
		t.Fatal("expected auto-provisioned asset to be active=false (flagged for review)")
	}
	if decimals != 7 {
		t.Fatalf("expected decimals 7, got %d", decimals)
	}
}

// TestResolveAsset_ChainScoped_SameCodeDifferentChains proves the third
// acceptance criterion directly: the same asset code on two different
// chains resolves to two distinct rows, never conflated.
func TestResolveAsset_ChainScoped_SameCodeDifferentChains(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	fx1 := seedFixture(t, db, false, nil, nil)
	fx2 := seedFixture(t, db, false, nil, nil)

	id1, err := pg.ResolveAsset(context.Background(), fx1.ChainID, "USDX", nil, 7)
	if err != nil {
		t.Fatalf("ResolveAsset chain 1: %v", err)
	}
	id2, err := pg.ResolveAsset(context.Background(), fx2.ChainID, "USDX", nil, 7)
	if err != nil {
		t.Fatalf("ResolveAsset chain 2: %v", err)
	}

	if id1 == id2 {
		t.Fatal("expected distinct asset rows per chain, got the same id")
	}
}

// TestResolveAsset_RaceDoesNotDowngradeVerifiedAsset proves the ON CONFLICT
// DO UPDATE path is a genuine no-op on an already-active row — resolving a
// seeded, verified asset again must never flip it back toward
// active=false, even though the auto-provision call site always passes
// active=false as the *insert* value.
func TestResolveAsset_RaceDoesNotDowngradeVerifiedAsset(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	stellarID := stellarChainID(t, db)

	_, err := pg.ResolveAsset(context.Background(), stellarID, "XLM", nil, 7)
	if err != nil {
		t.Fatalf("ResolveAsset: %v", err)
	}

	var active bool
	if err := db.QueryRow(`
		SELECT active FROM assets WHERE chain_id = $1 AND symbol = 'XLM' AND contract_or_issuer IS NULL`,
		stellarID).Scan(&active); err != nil {
		t.Fatalf("query: %v", err)
	}
	if !active {
		t.Fatal("resolving an already-verified asset must not downgrade it to active=false")
	}
}

// TestResolveAsset_ConcurrentUnknownAsset_OneRowCreated proves the atomic
// upsert holds under a real race: two goroutines resolving the SAME unseen
// asset simultaneously must produce exactly one row, both callers agreeing
// on its id — mirrors the concurrency-proof pattern already established for
// the confirmation poller.
func TestResolveAsset_ConcurrentUnknownAsset_OneRowCreated(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	fx := seedFixture(t, db, false, nil, nil)

	const workers = 8
	ids := make([]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	start := make(chan struct{})

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			ids[i], errs[i] = pg.ResolveAsset(context.Background(), fx.ChainID, "RACECOIN", nil, 7)
		}(i)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("worker %d: %v", i, err)
		}
	}
	for i := 1; i < workers; i++ {
		if ids[i] != ids[0] {
			t.Fatalf("expected all workers to resolve to the same asset id, got %s and %s", ids[0], ids[i])
		}
	}

	var count int
	if err := db.QueryRow(`SELECT count(*) FROM assets WHERE chain_id = $1 AND symbol = 'RACECOIN'`, fx.ChainID).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 row created despite %d concurrent callers, got %d", workers, count)
	}
}

// TestUnverifiedAssetsView_ShowsAutoProvisionedAsset proves the ops-facing
// view actually surfaces what ResolveAsset auto-provisions, end-to-end
// through the real view rather than just checking the table directly.
func TestUnverifiedAssetsView_ShowsAutoProvisionedAsset(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	fx := seedFixture(t, db, false, nil, nil)

	assetID, err := pg.ResolveAsset(context.Background(), fx.ChainID, "MYSTERYCOIN", nil, 7)
	if err != nil {
		t.Fatalf("ResolveAsset: %v", err)
	}

	var symbol string
	if err := db.QueryRow(`SELECT symbol FROM admin_v_unverified_assets WHERE asset_id = $1`, assetID).Scan(&symbol); err != nil {
		t.Fatalf("expected auto-provisioned asset in admin_v_unverified_assets: %v", err)
	}
	if symbol != "MYSTERYCOIN" {
		t.Fatalf("expected symbol MYSTERYCOIN, got %s", symbol)
	}

	// Seeded, verified XLM must NOT appear — it's active=true.
	var count int
	stellarID := stellarChainID(t, db)
	if err := db.QueryRow(`
		SELECT count(*) FROM admin_v_unverified_assets av
		JOIN assets a ON a.id = av.asset_id
		WHERE a.chain_id = $1 AND a.symbol = 'XLM'`, stellarID).Scan(&count); err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 0 {
		t.Fatal("seeded, verified XLM should not appear in admin_v_unverified_assets")
	}
}
