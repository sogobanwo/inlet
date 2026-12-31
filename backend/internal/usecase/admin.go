package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"time"

	"slices" // add to imports

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrCaseNotFound          = errors.New("reconciliation case not found")
	ErrCaseAlreadyTerminal   = errors.New("reconciliation case already resolved or written off")
	ErrDuplicateCase         = errors.New("a reconciliation case already exists for this transfer")
	ErrTransferAlreadyRouted = errors.New("transfer is already routed")
	ErrInvalidDepositRoute   = errors.New("deposit route does not belong to this transfer's monitored account")
	ErrWriteOffNoteRequired  = errors.New("a resolution note is required to write off a case")
	ErrChainNotFound         = errors.New("chain not found")
	ErrChainAlreadyHalted    = errors.New("chain is already halted")
	ErrChainNotHalted        = errors.New("chain is not halted")
	ErrHaltReasonRequired    = errors.New("a reason is required to halt a chain")
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrDuplicateAddress   = errors.New("address already monitored on this chain")
	ErrNotFound           = errors.New("not found")
	ErrInvalidEnvironment = errors.New("environment must be sandbox or production")
	ErrUserNotFound       = errors.New("user not found")
)

const adminSessionTTL = 12 * time.Hour

// AdminService handles admin login and session validation. Mirrors
// api_keys' show-once/hash-only convention exactly: the raw session token
// is returned to the caller once and never stored only its SHA-256 hash
// persists in admin_sessions.
type AdminService struct {
	creds    AdminCredentialStore
	sessions AdminSessionStore
	emails   Emails
	log      *slog.Logger
}

func NewAdminService(creds AdminCredentialStore, sessions AdminSessionStore, emails Emails, log *slog.Logger) *AdminService {
	return &AdminService{creds: creds, sessions: sessions, emails: emails, log: log}
}

// Login checks the password and emails a code. It returns a token to send back
// with that code.
func (a *AdminService) Login(ctx context.Context, email, password string) (codeToken string, err error) {
	id, hash, active, found, err := a.creds.AdminCredentials(ctx, email)
	if err != nil {
		return "", err
	}
	if !found || !active || hash == nil {
		return "", ErrInvalidCredentials
	}
	if err := bcrypt.CompareHashAndPassword([]byte(*hash), []byte(password)); err != nil {
		return "", ErrInvalidCredentials
	}

	token, code, keep, err := newCode()
	if err != nil {
		return "", err
	}
	return token, a.sessions.StartAdminCode(ctx, id, keep, a.emails.StaffCode(email, code))
}

// ConfirmLogin starts a session if the emailed code is right.
func (a *AdminService) ConfirmLogin(ctx context.Context, codeToken, code string) (string, error) {
	id, err := a.sessions.ConfirmAdminCode(ctx, sha256Hex(codeToken), codeHash(codeToken, strings.Join(strings.Fields(code), "")))
	if err != nil {
		return "", err
	}
	token, err := randomToken()
	if err != nil {
		return "", err
	}
	if err := a.sessions.CreateAdminSession(ctx, id, sha256Hex(token), time.Now().Add(adminSessionTTL)); err != nil {
		return "", err
	}
	if err := a.sessions.TouchAdminLastLogin(ctx, id); err != nil {
		a.log.Warn("touch admin last_login_at", "admin_user_id", id, "err", err)
	}
	return token, nil
}

func (a *AdminService) ValidateSession(ctx context.Context, token string) (*AdminIdentity, error) {
	return a.sessions.ValidateAdminSession(ctx, sha256Hex(token))
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// AdminRole mirrors admin_users.role's CHECK constraint exactly — kept as
// named constants rather than bare strings so a typo can't silently create
// a role that passes Go compilation but never matches any real admin.
type AdminRole string

const (
	RoleSuperadmin AdminRole = "superadmin"
	RoleOps        AdminRole = "ops"
	RoleSupport    AdminRole = "support"
	RoleReadOnly   AdminRole = "read_only"
)

var ErrForbidden = errors.New("insufficient role for this action")

var ErrDuplicateEmail = errors.New("email already in use")

// RequireRole checks identity.Role against an allow-list. Centralized here
// rather than string-compared inline per handler, so the mapping from
// "which roles can do X" is auditable in one place, not scattered.
func RequireRole(identity *AdminIdentity, allowed ...AdminRole) error {
	if slices.Contains(allowed, AdminRole(identity.Role)) {
		return nil
	}
	return ErrForbidden
}
