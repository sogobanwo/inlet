//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"testing"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

// TestWrongMemoDeposit_AppearsInReconciliationQueue mirrors T14/T20: a
// deposit whose memo matches no route must still be recorded (criterion 1)
// AND must surface in admin_v_reconciliation_queue for ops to act on —
// proving the whole chain from ProcessBlock through the schema's own view,
// not just that a row with a NULL deposit_route_id exists somewhere.
func TestWrongMemoDeposit_AppearsInReconciliationQueue(t *testing.T) {
	db := openTestDB(t)
	fx := seedFixture(t, db, false, nil, nil)
	_ = seedRoute(t, db, fx, s("id"), s("1001"), true) // only matches memo "1001"

	pg := repo.NewPostgres(db)
	in := usecase.NewIngest(pg, pg, testLogger())

	transfer := mkTransfer(fx, "wrongmemotxhash0000000000000000000000000000000000000000000000", 0, "50000000")
	transfer.MemoType, transfer.Memo = s("id"), s("9999") // wrong memo — customer error / no route configured

	if err := in.ProcessBlock(context.Background(), fx.ChainID, 1, "blockhash0001", []entity.Transfer{transfer}); err != nil {
		t.Fatalf("ProcessBlock: %v", err)
	}

	var memo sql.NullString
	var caseStatus sql.NullString
	err := db.QueryRow(`
		SELECT memo, case_status FROM admin_v_reconciliation_queue WHERE tx_hash = $1`,
		transfer.TxHash).Scan(&memo, &caseStatus)
	if err != nil {
		t.Fatalf("expected row in admin_v_reconciliation_queue, got: %v", err)
	}
	if !memo.Valid || memo.String != "9999" {
		t.Fatalf("expected memo 9999 in reconciliation queue row, got %v", memo)
	}
	// No reconciliation_cases row was created — that's a separate,
	// ops-driven workflow step (case creation), not automatic on insert.
	// case_status should be NULL via the view's LEFT JOIN.
	if caseStatus.Valid {
		t.Fatalf("expected no case yet (LEFT JOIN NULL), got status %q", caseStatus.String)
	}
}
