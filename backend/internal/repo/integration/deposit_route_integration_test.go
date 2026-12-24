//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/repo"
)

func chainName(t *testing.T, db *sql.DB, chainID string) string {
	t.Helper()
	var name string
	if err := db.QueryRow(`SELECT name FROM chains WHERE id = $1`, chainID).Scan(&name); err != nil {
		t.Fatalf("lookup chain name: %v", err)
	}
	return name
}

func seedSecondWalletUser(t *testing.T, db *sql.DB) (userID, walletID string) {
	t.Helper()
	suffix := uuid.NewString()[:8]
	if err := db.QueryRow(`INSERT INTO users (email) VALUES ($1) RETURNING id`,
		"depuser-"+suffix+"@test.invalid").Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := db.QueryRow(`INSERT INTO wallets (user_id) VALUES ($1) RETURNING id`, userID).Scan(&walletID); err != nil {
		t.Fatalf("seed wallet: %v", err)
	}
	return userID, walletID
}

func seedUserForWallet(t *testing.T, db *sql.DB, walletID string) string {
	t.Helper()
	var userID string
	if err := db.QueryRow(`SELECT user_id FROM wallets WHERE id = $1`, walletID).Scan(&userID); err != nil {
		t.Fatalf("lookup wallet's user: %v", err)
	}
	return userID
}

func TestCreateDepositRoute_MemoChain_EveryRouteGetsAMemo(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userA := seedUserForWallet(t, db, fx.WalletID)
	userB, walletB := seedSecondWalletUser(t, db)
	pg := repo.NewPostgres(db)
	chain := chainName(t, db, fx.ChainID)

	for i, c := range []struct{ user, wallet, memo string }{
		{userA, fx.WalletID, "1001"}, // the first customer gets no special treatment
		{userA, fx.WalletID, "1002"},
		{userB, walletB, "1003"},
	} {
		route, err := pg.CreateDepositRoute(context.Background(), c.wallet, c.user, "sandbox", chain)
		if err != nil {
			t.Fatalf("route %d: %v", i, err)
		}
		if route.MemoType == nil || *route.MemoType != "id" || route.Memo == nil || *route.Memo != c.memo {
			t.Fatalf("route %d: expected id memo %s, got type=%v memo=%v", i, c.memo, route.MemoType, route.Memo)
		}
		if route.Address == "" {
			t.Fatalf("route %d: expected a non-empty account address", i)
		}
	}
}

// Without memos an account can only belong to one wallet. The slot stays
// occupied after deactivation (T15b: deactivate, never delete).
func TestCreateDepositRoute_NoMemoChain_WholeAccountOnce(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	if _, err := db.Exec(`UPDATE chains SET supports_memo = false WHERE id = $1`, fx.ChainID); err != nil {
		t.Fatalf("disable memos: %v", err)
	}
	userA := seedUserForWallet(t, db, fx.WalletID)
	userB, walletB := seedSecondWalletUser(t, db)
	pg := repo.NewPostgres(db)
	chain := chainName(t, db, fx.ChainID)

	whole, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userA, "sandbox", chain)
	if err != nil {
		t.Fatalf("whole-account create: %v", err)
	}
	if whole.MemoType != nil || whole.Memo != nil {
		t.Fatalf("expected a whole-account route, got type=%v memo=%v", whole.MemoType, whole.Memo)
	}
	if _, err := pg.CreateDepositRoute(context.Background(), walletB, userB, "sandbox", chain); !errors.Is(err, repo.ErrMemoNotSupported) {
		t.Fatalf("expected ErrMemoNotSupported, got %v", err)
	}
	if err := pg.DeactivateDepositRoute(context.Background(), whole.ID, userA); err != nil {
		t.Fatalf("deactivate: %v", err)
	}
	if _, err := pg.CreateDepositRoute(context.Background(), walletB, userB, "sandbox", chain); !errors.Is(err, repo.ErrMemoNotSupported) {
		t.Fatalf("expected the slot to stay occupied after deactivation, got %v", err)
	}
}

func TestCreateDepositRoute_UnknownChain_ReturnsCleanError(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userID := seedUserForWallet(t, db, fx.WalletID)
	pg := repo.NewPostgres(db)

	_, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userID, "sandbox", "does-not-exist")
	if !errors.Is(err, repo.ErrChainNotFound) {
		t.Fatalf("expected ErrChainNotFound, got %v", err)
	}
}

func TestCreateDepositRoute_UnknownWallet_ReturnsCleanError(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userID := seedUserForWallet(t, db, fx.WalletID)
	pg := repo.NewPostgres(db)

	_, err := pg.CreateDepositRoute(context.Background(), "00000000-0000-0000-0000-000000000000", userID, "sandbox", chainName(t, db, fx.ChainID))
	if !errors.Is(err, repo.ErrWalletNotFound) {
		t.Fatalf("expected ErrWalletNotFound, got %v", err)
	}
}

func TestCreateDepositRoute_CrossTenantWallet_ReturnsWalletNotFound(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)
	otherUser, _ := seedSecondWalletUser(t, db)

	_, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, otherUser, "sandbox", chainName(t, db, fx.ChainID))
	if !errors.Is(err, repo.ErrWalletNotFound) {
		t.Fatalf("expected ErrWalletNotFound for cross-tenant wallet access, got %v", err)
	}
}

func TestDeactivateDepositRoute_Success(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userID := seedUserForWallet(t, db, fx.WalletID)
	pg := repo.NewPostgres(db)

	route, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userID, "sandbox", chainName(t, db, fx.ChainID))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := pg.DeactivateDepositRoute(context.Background(), route.ID, userID); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	var active bool
	if err := db.QueryRow(`SELECT active FROM deposit_routes WHERE id = $1`, route.ID).Scan(&active); err != nil {
		t.Fatalf("query: %v", err)
	}
	if active {
		t.Fatal("expected the route to be inactive after deactivation")
	}
}

func TestDeactivateDepositRoute_CrossTenant_ReturnsNotFound(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userA := seedUserForWallet(t, db, fx.WalletID)
	pg := repo.NewPostgres(db)

	route, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userA, "sandbox", chainName(t, db, fx.ChainID))
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	userB, _ := seedSecondWalletUser(t, db)
	err = pg.DeactivateDepositRoute(context.Background(), route.ID, userB)
	if !errors.Is(err, repo.ErrRouteNotFound) {
		t.Fatalf("expected ErrRouteNotFound for cross-tenant deactivate, got %v", err)
	}

	var active bool
	if err := db.QueryRow(`SELECT active FROM deposit_routes WHERE id = $1`, route.ID).Scan(&active); err != nil {
		t.Fatalf("query: %v", err)
	}
	if !active {
		t.Fatal("cross-tenant deactivate must not have actually deactivated the route")
	}
}

func TestDeactivateDepositRoute_Nonexistent_ReturnsNotFound(t *testing.T) {
	db := openTestDB(t)
	userID, _ := seedSecondWalletUser(t, db)
	pg := repo.NewPostgres(db)

	err := pg.DeactivateDepositRoute(context.Background(), "00000000-0000-0000-0000-000000000000", userID)
	if !errors.Is(err, repo.ErrRouteNotFound) {
		t.Fatalf("expected ErrRouteNotFound, got %v", err)
	}
}

// TestCreateDepositRoute_ConcurrentCreations_NoDuplicateMemos is the actual
// point of this issue: many goroutines racing to create routes on the SAME
// account must never produce duplicate memos, and none may claim the whole
// shared account  proven under a real race with the Go race detector watching, not asserted by argument.
func TestCreateDepositRoute_ConcurrentCreations_NoDuplicateMemos(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)
	chain := chainName(t, db, fx.ChainID)

	const workers = 20
	type walletUser struct{ userID, walletID string }
	wallets := make([]walletUser, workers)
	for i := range wallets {
		u, w := seedSecondWalletUser(t, db)
		wallets[i] = walletUser{u, w}
	}

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, workers)
	memoTypes := make([]*string, workers)
	memos := make([]*string, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			route, err := pg.CreateDepositRoute(context.Background(), wallets[i].walletID, wallets[i].userID, "sandbox", chain)
			errs[i] = err
			if err == nil {
				memoTypes[i] = route.MemoType
				memos[i] = route.Memo
			}
		}(i)
	}
	close(start)
	wg.Wait()

	seenMemos := map[string]int{}
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d: unexpected error: %v", i, errs[i])
		}
		if memoTypes[i] == nil || memos[i] == nil {
			t.Fatalf("worker %d: got a route without a memo on a shared account", i)
		}
		seenMemos[*memos[i]]++
	}

	for memo, count := range seenMemos {
		if count > 1 {
			t.Fatalf("duplicate memo %q allocated %d times", memo, count)
		}
	}
	if len(seenMemos) != workers {
		t.Fatalf("expected %d distinct memos, got %d", workers, len(seenMemos))
	}

	var dbCount int
	if err := db.QueryRow(`SELECT count(*) FROM deposit_routes WHERE monitored_account_id = $1`, fx.MonitoredAccountID).Scan(&dbCount); err != nil {
		t.Fatalf("query: %v", err)
	}
	if dbCount != workers {
		t.Fatalf("expected %d rows in deposit_routes, got %d", workers, dbCount)
	}
}
