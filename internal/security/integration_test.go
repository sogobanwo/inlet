//go:build integration

package security // Use your actual package name here

import (
	"database/sql"
	"testing"

	_ "github.com/lib/pq" // Or github.com/jackc/pgx/v5/stdlib
)

func TestRoleTruncateRestrictions(t *testing.T) {
	// Connect using the restricted administrative role
	db, err := sql.Open("postgres", "postgres://svc_admin:use_a_secure_vault_secret_admin@localhost:5432/inletdb?sslmode=disable")
	if err != nil {
		t.Fatalf("failed to connect to database: %v", err)
	}
	defer db.Close()

	// Try to truncate the audit log—this MUST fail by spec
	_, err = db.Exec("TRUNCATE TABLE admin_audit_log;")
	if err == nil {
		t.Fatal("Security Regression: Expected TRUNCATE to fail for svc_admin (lack of ownership), but it succeeded!")
	}
}
