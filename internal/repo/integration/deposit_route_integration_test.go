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

func TestCreateDepositRoute_FirstOnAccount_GetsWholeAccount(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userID := seedUserForWallet(t, db, fx.WalletID)
	pg := repo.NewPostgres(db)

	route, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userID, chainName(t, db, fx.ChainID))
	if err != nil {
		t.Fatalf("CreateDepositRoute: %v", err)
	}
	if route.MemoType != nil || route.Memo != nil {
		t.Fatalf("expected whole-account route (nil memo), got type=%v memo=%v", route.MemoType, route.Memo)
	}
	if route.Address == "" {
		t.Fatal("expected a non-empty account address")
	}
}

func TestCreateDepositRoute_SecondOnAccount_GetsMemoRoute(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userID := seedUserForWallet(t, db, fx.WalletID)
	pg := repo.NewPostgres(db)
	chain := chainName(t, db, fx.ChainID)

	first, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userID, chain)
	if err != nil {
		t.Fatalf("first CreateDepositRoute: %v", err)
	}
	if first.MemoType != nil {
		t.Fatal("expected the first route to be whole-account")
	}

	second, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userID, chain)
	if err != nil {
		t.Fatalf("second CreateDepositRoute: %v", err)
	}
	if second.MemoType == nil || *second.MemoType != "id" {
		t.Fatalf("expected the second route to be memo-type, got %v", second.MemoType)
	}
	if second.Memo == nil || *second.Memo != "1001" {
		t.Fatalf("expected first allocated memo to be 1001, got %v", second.Memo)
	}
}

// TestCreateDepositRoute_DifferentCustomerAfterWholeAccountTaken proves the
// "first CUSTOMER TO CLAIM THE ACCOUNT" semantics: a second, unrelated
// wallet creating a route on the same already-claimed account gets a memo,
// not an error and not a second whole-account slot (T12c).
func TestCreateDepositRoute_DifferentCustomerAfterWholeAccountTaken(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userA := seedUserForWallet(t, db, fx.WalletID)
	pg := repo.NewPostgres(db)
	chain := chainName(t, db, fx.ChainID)

	if _, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userA, chain); err != nil {
		t.Fatalf("customer A's whole-account create: %v", err)
	}

	userB, walletB := seedSecondWalletUser(t, db)
	routeB, err := pg.CreateDepositRoute(context.Background(), walletB, userB, chain)
	if err != nil {
		t.Fatalf("customer B's create: %v", err)
	}
	if routeB.MemoType == nil || *routeB.MemoType != "id" {
		t.Fatalf("expected customer B to get a memo route, got %v", routeB.MemoType)
	}
}

// TestCreateDepositRoute_DeactivatedWholeAccountRoute_StillBlocksNewOne
// proves the slot stays occupied even after deactivation (T15b: deactivate,
// never delete) — HasWholeAccountRoute must not filter on active.
func TestCreateDepositRoute_DeactivatedWholeAccountRoute_StillBlocksNewOne(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userA := seedUserForWallet(t, db, fx.WalletID)
	pg := repo.NewPostgres(db)
	chain := chainName(t, db, fx.ChainID)

	whole, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userA, chain)
	if err != nil {
		t.Fatalf("create whole-account route: %v", err)
	}
	if err := pg.DeactivateDepositRoute(context.Background(), whole.ID, userA); err != nil {
		t.Fatalf("deactivate: %v", err)
	}

	userB, walletB := seedSecondWalletUser(t, db)
	routeB, err := pg.CreateDepositRoute(context.Background(), walletB, userB, chain)
	if err != nil {
		t.Fatalf("create after deactivated whole-account: %v", err)
	}
	if routeB.MemoType == nil {
		t.Fatal("expected a memo route — the whole-account slot must stay occupied even after deactivation")
	}
}

func TestCreateDepositRoute_UnknownChain_ReturnsCleanError(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userID := seedUserForWallet(t, db, fx.WalletID)
	pg := repo.NewPostgres(db)

	_, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userID, "does-not-exist")
	if !errors.Is(err, repo.ErrChainNotFound) {
		t.Fatalf("expected ErrChainNotFound, got %v", err)
	}
}

func TestCreateDepositRoute_UnknownWallet_ReturnsCleanError(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userID := seedUserForWallet(t, db, fx.WalletID)
	pg := repo.NewPostgres(db)

	_, err := pg.CreateDepositRoute(context.Background(), "00000000-0000-0000-0000-000000000000", userID, chainName(t, db, fx.ChainID))
	if !errors.Is(err, repo.ErrWalletNotFound) {
		t.Fatalf("expected ErrWalletNotFound, got %v", err)
	}
}

func TestCreateDepositRoute_CrossTenantWallet_ReturnsWalletNotFound(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	pg := repo.NewPostgres(db)
	otherUser, _ := seedSecondWalletUser(t, db)

	// otherUser trying to create a route on fx's wallet, which belongs to a
	// different user — same no-existence-leak pattern as GetWalletForUser.
	_, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, otherUser, chainName(t, db, fx.ChainID))
	if !errors.Is(err, repo.ErrWalletNotFound) {
		t.Fatalf("expected ErrWalletNotFound for cross-tenant wallet access, got %v", err)
	}
}

func TestDeactivateDepositRoute_Success(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	userID := seedUserForWallet(t, db, fx.WalletID)
	pg := repo.NewPostgres(db)

	route, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userID, chainName(t, db, fx.ChainID))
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

	route, err := pg.CreateDepositRoute(context.Background(), fx.WalletID, userA, chainName(t, db, fx.ChainID))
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
// account must never produce duplicate memos, and exactly one of them
// (whoever wins the race) gets the whole-account slot — proven under a
// real race with the Go race detector watching, not asserted by argument.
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
			route, err := pg.CreateDepositRoute(context.Background(), wallets[i].walletID, wallets[i].userID, chain)
			errs[i] = err
			if err == nil {
				memoTypes[i] = route.MemoType
				memos[i] = route.Memo
			}
		}(i)
	}
	close(start)
	wg.Wait()

	wholeAccountCount := 0
	seenMemos := map[string]int{}
	for i := 0; i < workers; i++ {
		if errs[i] != nil {
			t.Fatalf("worker %d: unexpected error: %v", i, errs[i])
		}
		if memoTypes[i] == nil {
			wholeAccountCount++
			continue
		}
		if memos[i] == nil {
			t.Fatalf("worker %d: memo-type route with nil memo", i)
		}
		seenMemos[*memos[i]]++
	}

	if wholeAccountCount != 1 {
		t.Fatalf("expected exactly 1 whole-account route among %d concurrent creations, got %d", workers, wholeAccountCount)
	}
	for memo, count := range seenMemos {
		if count > 1 {
			t.Fatalf("duplicate memo %q allocated %d times", memo, count)
		}
	}
	if len(seenMemos) != workers-1 {
		t.Fatalf("expected %d distinct memos, got %d", workers-1, len(seenMemos))
	}

	// Cross-check against the DB directly, not just the returned values.
	var dbCount int
	if err := db.QueryRow(`SELECT count(*) FROM deposit_routes WHERE monitored_account_id = $1`, fx.MonitoredAccountID).Scan(&dbCount); err != nil {
		t.Fatalf("query: %v", err)
	}
	if dbCount != workers {
		t.Fatalf("expected %d rows in deposit_routes, got %d", workers, dbCount)
	}
}
