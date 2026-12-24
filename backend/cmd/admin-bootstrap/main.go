// Command admin-bootstrap creates the first staff account.
//
// POST /admin/staff needs a superadmin session, so the very first superadmin
// cannot be created through the API. This command fills that gap: it inserts
// one admin_users row with a server-generated password (shown once, only the
// bcrypt hash is stored) and writes an admin_audit_log row attributed to the
// seeded system actor, both in one transaction.
//
// It refuses to touch an existing email, so it can never reset or hijack an
// account. Run it by hand against the database you intend to bootstrap:
//
//	DATABASE_URL='postgres://USER:PASS@localhost:5438/DB?sslmode=disable' \
//	  go run ./cmd/admin-bootstrap -email you@example.com -name "Your Name"
package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	_ "github.com/lib/pq"
	"golang.org/x/crypto/bcrypt"
)

const systemActorEmail = "system@internal.inlet"

func main() {
	email := flag.String("email", "", "email for the new account (required)")
	name := flag.String("name", "", "display name")
	role := flag.String("role", "superadmin", "superadmin | ops | support | read_only")
	flag.Parse()

	if err := run(*email, *name, *role); err != nil {
		fmt.Fprintln(os.Stderr, "admin-bootstrap:", err)
		os.Exit(1)
	}
}

func run(email, name, role string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !strings.Contains(email, "@") {
		return fmt.Errorf("-email is required and must look like an email address")
	}
	switch role {
	case "superadmin", "ops", "support", "read_only":
	default:
		return fmt.Errorf("invalid -role %q", role)
	}
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}

	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Errorf("generate password: %w", err)
	}
	password := base64.RawURLEncoding.EncodeToString(buf)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer db.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var systemID string
	if err := tx.QueryRowContext(ctx,
		`SELECT id FROM admin_users WHERE email = $1`, systemActorEmail).Scan(&systemID); err != nil {
		return fmt.Errorf("system actor %s not found (is migration 000012 applied?): %w", systemActorEmail, err)
	}

	var newID string
	err = tx.QueryRowContext(ctx, `
		INSERT INTO admin_users (email, display_name, role, password_hash)
		VALUES ($1, NULLIF($2, ''), $3, $4)
		ON CONFLICT (email) DO NOTHING
		RETURNING id`, email, name, role, string(hash)).Scan(&newID)
	if err == sql.ErrNoRows {
		return fmt.Errorf("an account for %s already exists; refusing to modify it", email)
	}
	if err != nil {
		return fmt.Errorf("insert admin: %w", err)
	}

	// The detail carries the role and email only: never the password or hash.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO admin_audit_log (admin_user_id, action, entity_type, entity_id, detail)
		VALUES ($1, 'staff.bootstrap', 'admin_users', $2, jsonb_build_object('email', $3::text, 'role', $4::text))`,
		systemID, newID, email, role); err != nil {
		return fmt.Errorf("write audit row: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}

	fmt.Printf("created %s (%s)\n", email, role)
	fmt.Printf("password (shown once, store it now): %s\n", password)
	return nil
}
