//go:build integration

package repo_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

func seedKYCCustomer(t *testing.T, db *sql.DB, status string) string {
	t.Helper()
	var id string
	if err := db.QueryRow(
		`INSERT INTO users (email, kyc_status) VALUES ($1, $2) RETURNING id`,
		"cust-"+uuid.NewString()+"@example.com", status).Scan(&id); err != nil {
		t.Fatalf("seed customer: %v", err)
	}
	return id
}

func setKYC(pg *repo.Postgres, adminID, customerID string, status usecase.KYCStatus, note string) error {
	ctx := context.Background()
	tx, err := pg.BeginAdminMutationTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	if err := tx.SetCustomerKYCStatus(ctx, meta, customerID, status, note); err != nil {
		return err
	}
	return tx.Commit()
}

type kycAudit struct {
	Before map[string]any `json:"before"`
	After  map[string]any `json:"after"`
	Note   string         `json:"note"`
}

func kycAuditRows(t *testing.T, db *sql.DB, customerID string) []kycAudit {
	t.Helper()
	rows, err := db.Query(
		`SELECT detail FROM admin_audit_log WHERE action = 'user.kyc_update' AND entity_id = $1 ORDER BY created_at, id`,
		customerID)
	if err != nil {
		t.Fatalf("query audit rows: %v", err)
	}
	defer rows.Close()
	var out []kycAudit
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			t.Fatalf("scan audit row: %v", err)
		}
		var a kycAudit
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatalf("audit detail is not JSON: %v (%s)", err, raw)
		}
		out = append(out, a)
	}
	return out
}

func kycStatusOf(t *testing.T, db *sql.DB, customerID string) string {
	t.Helper()
	var s string
	if err := db.QueryRow(`SELECT kyc_status FROM users WHERE id = $1`, customerID).Scan(&s); err != nil {
		t.Fatalf("read kyc_status: %v", err)
	}
	return s
}

func TestSetCustomerKYCStatus_RoundTripWithAuditAndDiff(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)
	id := seedKYCCustomer(t, db, "pending")

	if err := setKYC(pg, adminID, id, usecase.KYCVerified, "documents reviewed"); err != nil {
		t.Fatalf("pending -> verified: %v", err)
	}
	if got := kycStatusOf(t, db, id); got != "verified" {
		t.Fatalf("expected verified, got %q", got)
	}

	// Any transition inside the vocabulary is allowed, including backwards.
	if err := setKYC(pg, adminID, id, usecase.KYCRejected, ""); err != nil {
		t.Fatalf("verified -> rejected: %v", err)
	}

	audit := kycAuditRows(t, db, id)
	if len(audit) != 2 {
		t.Fatalf("expected 2 audit rows, got %d", len(audit))
	}
	first, second := audit[0], audit[1]
	if first.Before["kyc_status"] != "pending" || first.After["kyc_status"] != "verified" || first.Note != "documents reviewed" {
		t.Fatalf("unexpected first diff: %+v", first)
	}
	if second.Before["kyc_status"] != "verified" || second.After["kyc_status"] != "rejected" || second.Note != "" {
		t.Fatalf("unexpected second diff: %+v", second)
	}
}

func TestSetCustomerKYCStatus_Unchanged_IsRejectedAndNotAudited(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)
	id := seedKYCCustomer(t, db, "verified")

	err := setKYC(pg, adminID, id, usecase.KYCVerified, "")

	if !errors.Is(err, usecase.ErrKYCStatusUnchanged) {
		t.Fatalf("expected ErrKYCStatusUnchanged, got %v", err)
	}
	if n := len(kycAuditRows(t, db, id)); n != 0 {
		t.Fatalf("a no-op change must not write an audit row, got %d", n)
	}
}

func TestSetCustomerKYCStatus_InvalidValue_NeverReachesTheDatabase(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)
	id := seedKYCCustomer(t, db, "pending")

	for _, bad := range []usecase.KYCStatus{"approved", "Verified", "", "verified "} {
		if err := setKYC(pg, adminID, id, bad, ""); !errors.Is(err, usecase.ErrInvalidKYCStatus) {
			t.Errorf("status %q: expected ErrInvalidKYCStatus, got %v", bad, err)
		}
	}
	if got := kycStatusOf(t, db, id); got != "pending" {
		t.Fatalf("status must be untouched, got %q", got)
	}
	if n := len(kycAuditRows(t, db, id)); n != 0 {
		t.Fatalf("rejected input must not be audited, got %d rows", n)
	}
}

func TestSetCustomerKYCStatus_UnknownOrMalformedID_ReturnsNotFound(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)

	for _, id := range []string{"00000000-0000-0000-0000-000000000000", "nope", "", "1; DROP TABLE users"} {
		if err := setKYC(pg, adminID, id, usecase.KYCVerified, ""); !errors.Is(err, usecase.ErrCustomerNotFound) {
			t.Errorf("id %q: expected ErrCustomerNotFound, got %v", id, err)
		}
	}
}

// The status change and its audit row are one unit: roll back and neither exists.
func TestSetCustomerKYCStatus_RollbackLeavesNeitherChangeNorAudit(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	adminID := seedAdminUser(t, db)
	id := seedKYCCustomer(t, db, "pending")

	ctx := context.Background()
	tx, err := pg.BeginAdminMutationTx(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	meta := usecase.AdminMutationMeta{AdminUserID: adminID, IPAddress: "203.0.113.5:1234"}
	if err := tx.SetCustomerKYCStatus(ctx, meta, id, usecase.KYCVerified, ""); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatalf("rollback: %v", err)
	}

	if got := kycStatusOf(t, db, id); got != "pending" {
		t.Fatalf("rolled-back change leaked: %q", got)
	}
	if n := len(kycAuditRows(t, db, id)); n != 0 {
		t.Fatalf("rolled-back change left %d audit rows", n)
	}
}

func TestGetCustomer_ReturnsDetailAndWalletCount(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	id := seedKYCCustomer(t, db, "pending")
	for i := 0; i < 2; i++ {
		if _, err := db.Exec(`INSERT INTO wallets (user_id, label) VALUES ($1, $2)`, id, "w-"+uuid.NewString()); err != nil {
			t.Fatalf("seed wallet: %v", err)
		}
	}

	d, err := pg.GetCustomer(context.Background(), id)
	if err != nil {
		t.Fatalf("GetCustomer: %v", err)
	}
	if d.ID != id || d.KYCStatus != "pending" || d.WalletCount != 2 || d.OrgName != nil {
		t.Fatalf("unexpected detail: %+v", d)
	}
}

func TestGetCustomer_UnknownOrMalformedID_ReturnsNotFound(t *testing.T) {
	pg := repo.NewPostgres(openTestDB(t))

	for _, id := range []string{"00000000-0000-0000-0000-000000000000", "nope", ""} {
		if _, err := pg.GetCustomer(context.Background(), id); !errors.Is(err, usecase.ErrCustomerNotFound) {
			t.Errorf("id %q: expected ErrCustomerNotFound, got %v", id, err)
		}
	}
}

func TestListCustomers_FiltersByStatusNewestFirstAndPages(t *testing.T) {
	db := openTestDB(t)
	pg := repo.NewPostgres(db)
	older := seedKYCCustomer(t, db, "rejected")
	newer := seedKYCCustomer(t, db, "rejected")
	_ = seedKYCCustomer(t, db, "pending")

	rejected := usecase.KYCRejected
	all, err := pg.ListCustomers(context.Background(), usecase.CustomerFilter{KYCStatus: &rejected, Limit: 200})
	if err != nil {
		t.Fatalf("ListCustomers: %v", err)
	}
	idx := map[string]int{}
	for i, c := range all {
		if c.KYCStatus != "rejected" {
			t.Fatalf("filter leaked a %q customer", c.KYCStatus)
		}
		idx[c.ID] = i
	}
	io, okOlder := idx[older]
	in, okNewer := idx[newer]
	if !okOlder || !okNewer || in >= io {
		t.Fatalf("expected both customers, newest first: older@%d(%v) newer@%d(%v)", io, okOlder, in, okNewer)
	}

	first, err := pg.ListCustomers(context.Background(), usecase.CustomerFilter{KYCStatus: &rejected, Limit: 1})
	if err != nil || len(first) != 1 || first[0].ID != newer {
		t.Fatalf("limit 1 must return the newest rejected customer, got %+v / %v", first, err)
	}
	second, err := pg.ListCustomers(context.Background(), usecase.CustomerFilter{KYCStatus: &rejected, Limit: 1, Offset: 1})
	if err != nil || len(second) != 1 || second[0].ID == newer {
		t.Fatalf("offset 1 must move past the newest, got %+v / %v", second, err)
	}
}

func TestListCustomers_RejectsInvalidFilterAndPaging(t *testing.T) {
	pg := repo.NewPostgres(openTestDB(t))
	bad := usecase.KYCStatus("approved")

	if _, err := pg.ListCustomers(context.Background(), usecase.CustomerFilter{KYCStatus: &bad, Limit: 10}); !errors.Is(err, usecase.ErrInvalidKYCStatus) {
		t.Errorf("expected ErrInvalidKYCStatus, got %v", err)
	}
	for _, f := range []usecase.CustomerFilter{{Limit: 0}, {Limit: -1}, {Limit: 10, Offset: -1}} {
		if _, err := pg.ListCustomers(context.Background(), f); err == nil {
			t.Errorf("expected an error for paging %+v", f)
		}
	}
}
