package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type fakeCredStore struct {
	id       string
	hash     *string
	active   bool
	found    bool
	credsErr error
}

func (f *fakeCredStore) AdminCredentials(_ context.Context, _ string) (string, *string, bool, bool, error) {
	return f.id, f.hash, f.active, f.found, f.credsErr
}

type fakeSessionStore struct {
	createErr   error
	touchErr    error
	validateID  *AdminIdentity
	validateErr error
	created     bool
	code        NewCode
	confirmErr  error
}

func (f *fakeSessionStore) CreateAdminSession(_ context.Context, _, _ string, _ time.Time) error {
	f.created = true
	return f.createErr
}
func (f *fakeSessionStore) StartAdminCode(_ context.Context, _ string, c NewCode, _ Email) error {
	f.code = c
	return nil
}
func (f *fakeSessionStore) ConfirmAdminCode(_ context.Context, _, _ string) (string, error) {
	return "admin-1", f.confirmErr
}
func (f *fakeSessionStore) TouchAdminLastLogin(_ context.Context, _ string) error { return f.touchErr }
func (f *fakeSessionStore) ValidateAdminSession(_ context.Context, _ string) (*AdminIdentity, error) {
	return f.validateID, f.validateErr
}

func hashPassword(t *testing.T, pw string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	return string(h)
}

func TestAdminService_Login_NeedsPasswordThenCode(t *testing.T) {
	hash := hashPassword(t, "correct horse battery staple")
	creds := &fakeCredStore{id: "admin-1", hash: &hash, active: true, found: true}
	sessions := &fakeSessionStore{}
	svc := NewAdminService(creds, sessions, Emails{}, testLog())

	token, err := svc.Login(context.Background(), "ops@inlet.example", "correct horse battery staple")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if token == "" {
		t.Fatal("expected a non-empty token")
	}
	if sessions.created || sessions.code.TokenHash != sha256Hex(token) {
		t.Fatal("the password alone must send a code and not start a session")
	}
	sessions.confirmErr = ErrWrongCode
	if _, err := svc.ConfirmLogin(context.Background(), token, "000000"); !errors.Is(err, ErrWrongCode) || sessions.created {
		t.Fatalf("a wrong code must not start a session: %v", err)
	}
	sessions.confirmErr = nil
	if session, err := svc.ConfirmLogin(context.Background(), token, "123456"); err != nil || session == "" || !sessions.created {
		t.Fatalf("expected a session: %v", err)
	}
}

func TestAdminService_Login_WrongPassword_ReturnsInvalidCredentials(t *testing.T) {
	hash := hashPassword(t, "the real password")
	creds := &fakeCredStore{id: "admin-1", hash: &hash, active: true, found: true}
	svc := NewAdminService(creds, &fakeSessionStore{}, Emails{}, testLog())

	_, err := svc.Login(context.Background(), "ops@inlet.example", "wrong password")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
}

func TestAdminService_Login_UnknownEmail_ReturnsInvalidCredentials(t *testing.T) {
	creds := &fakeCredStore{found: false}
	svc := NewAdminService(creds, &fakeSessionStore{}, Emails{}, testLog())

	_, err := svc.Login(context.Background(), "nobody@inlet.example", "anything")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials, got %v", err)
	}
}

func TestAdminService_Login_InactiveAdmin_ReturnsInvalidCredentials(t *testing.T) {
	hash := hashPassword(t, "correct password")
	creds := &fakeCredStore{id: "admin-1", hash: &hash, active: false, found: true}
	svc := NewAdminService(creds, &fakeSessionStore{}, Emails{}, testLog())

	_, err := svc.Login(context.Background(), "ops@inlet.example", "correct password")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for inactive admin, got %v", err)
	}
}

func TestAdminService_Login_NoPasswordSet_ReturnsInvalidCredentials(t *testing.T) {
	creds := &fakeCredStore{id: "admin-1", hash: nil, active: true, found: true}
	svc := NewAdminService(creds, &fakeSessionStore{}, Emails{}, testLog())

	_, err := svc.Login(context.Background(), "ops@inlet.example", "anything")
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials when no password_hash set, got %v", err)
	}
}

func TestAdminService_ValidateSession_DelegatesToStore(t *testing.T) {
	want := &AdminIdentity{AdminUserID: "admin-1", Role: "ops"}
	sessions := &fakeSessionStore{validateID: want}
	svc := NewAdminService(&fakeCredStore{}, sessions, Emails{}, testLog())

	got, err := svc.ValidateSession(context.Background(), "some-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != want {
		t.Fatalf("expected delegated identity, got %v", got)
	}
}
