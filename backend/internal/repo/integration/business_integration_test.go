//go:build integration

package repo_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/repo"
	"github.com/jes-labs/inlet/internal/usecase"
)

const goodPassword = "correct horse battery"

func randomEmail() string { return "p-" + uuid.NewString()[:12] + "@inlet.example" }

func businessService(t *testing.T, db *sql.DB) *usecase.BusinessService {
	t.Helper()
	svc, err := usecase.NewBusinessService(repo.NewPostgres(db))
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func who(t *testing.T, svc *usecase.BusinessService, token string) usecase.BusinessIdentity {
	t.Helper()
	id, err := svc.Session(context.Background(), token)
	if err != nil || id == nil {
		t.Fatalf("session: %v, %v", id, err)
	}
	return *id
}

func signUp(t *testing.T, svc *usecase.BusinessService) (usecase.BusinessIdentity, string) {
	t.Helper()
	token, err := svc.SignUp(context.Background(), "Kite Shop", "Ada", randomEmail(), goodPassword)
	if err != nil {
		t.Fatalf("sign up: %v", err)
	}
	return who(t, svc, token), token
}

func join(t *testing.T, svc *usecase.BusinessService, owner usecase.BusinessIdentity, role usecase.BusinessRole) (usecase.BusinessIdentity, string) {
	t.Helper()
	link, _, err := svc.Invite(context.Background(), owner, randomEmail(), role)
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	token, err := svc.AcceptInvite(context.Background(), link, "Bob", goodPassword)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	return who(t, svc, token), token
}

func keyHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func wantErr(t *testing.T, what string, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func TestBusiness_SignUpAndSignIn(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	owner, token := signUp(t, svc)
	if owner.Role != usecase.BusinessOwner || owner.BusinessName != "Kite Shop" {
		t.Fatalf("unexpected owner: %+v", owner)
	}

	var plain int
	if err := db.QueryRow(`SELECT count(*) FROM business_members m JOIN business_sessions s ON s.member_id = m.id
		WHERE m.id = $1 AND (m.password_hash = $2 OR s.token_hash = $3)`, owner.MemberID, goodPassword, token).Scan(&plain); err != nil || plain != 0 {
		t.Fatalf("a password or session was stored readable: %d, %v", plain, err)
	}

	_, err := svc.SignUp(ctx, "Other", "Eve", " "+owner.Email+" ", goodPassword)
	wantErr(t, "same email again", err, usecase.ErrDuplicateEmail)
	_, err = svc.SignUp(ctx, "Other", "Eve", randomEmail(), "short")
	wantErr(t, "short password", err, usecase.ErrWeakPassword)
	_, err = svc.SignIn(ctx, owner.Email, "not the password")
	wantErr(t, "wrong password", err, usecase.ErrInvalidCredentials)
	_, err = svc.SignIn(ctx, randomEmail(), goodPassword)
	wantErr(t, "unknown email", err, usecase.ErrInvalidCredentials)

	second, err := svc.SignIn(ctx, owner.Email, goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	wantErr(t, "wrong current password", svc.ChangePassword(ctx, owner, token, "nope", "another good one"), usecase.ErrWrongPassword)
	if err := svc.ChangePassword(ctx, owner, token, goodPassword, "another good one"); err != nil {
		t.Fatal(err)
	}
	if id, _ := svc.Session(ctx, second); id != nil {
		t.Error("changing the password must sign out other sessions")
	}
	who(t, svc, token)
	if err := svc.SignOut(ctx, token); err != nil {
		t.Fatal(err)
	}
	if id, _ := svc.Session(ctx, token); id != nil {
		t.Error("still signed in after signing out")
	}
}

func TestBusiness_InvitesWorkOnce(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	owner, _ := signUp(t, svc)
	email := randomEmail()

	old, _, err := svc.Invite(ctx, owner, email, usecase.BusinessViewer)
	if err != nil {
		t.Fatal(err)
	}
	link, _, err := svc.Invite(ctx, owner, email, usecase.BusinessDeveloper)
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.InviteDetails(ctx, old)
	wantErr(t, "a replaced link", err, usecase.ErrInviteNotFound)

	// Many clicks at once still make one member.
	var wg sync.WaitGroup
	var mu sync.Mutex
	won := 0
	for range 5 {
		wg.Go(func() {
			if _, err := svc.AcceptInvite(ctx, link, "Bob", goodPassword); err == nil {
				mu.Lock()
				won++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if won != 1 {
		t.Fatalf("the link worked %d times, want 1", won)
	}

	expired, _, err := svc.Invite(ctx, owner, randomEmail(), usecase.BusinessViewer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE business_invites SET expires_at = now() - interval '1 second' WHERE user_id = $1`, owner.UserID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.AcceptInvite(ctx, expired, "Bob", goodPassword)
	wantErr(t, "an expired link", err, usecase.ErrInviteNotFound)
}

func TestBusiness_LinkForAMemberResetsTheirPasswordOnly(t *testing.T) {
	t.Parallel()
	ctx, svc := context.Background(), businessService(t, openTestDB(t))
	owner, _ := signUp(t, svc)
	bob, bobToken := join(t, svc, owner, usecase.BusinessViewer)

	link, _, err := svc.Invite(ctx, owner, bob.Email, usecase.BusinessOwner)
	if err != nil {
		t.Fatal(err)
	}
	token, err := svc.AcceptInvite(ctx, link, "", "a brand new password")
	if err != nil {
		t.Fatal(err)
	}
	if got := who(t, svc, token); got.MemberID != bob.MemberID || got.Role != usecase.BusinessViewer || got.Name != "Bob" {
		t.Errorf("only the password should change, got %+v", got)
	}
	if id, _ := svc.Session(ctx, bobToken); id != nil {
		t.Error("the old session must end")
	}
}

func TestBusiness_KeysAuthenticateAndRevoke(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc, pg := businessService(t, db), repo.NewPostgres(db)
	owner, _ := signUp(t, svc)
	dev, _ := join(t, svc, owner, usecase.BusinessDeveloper)
	viewer, _ := join(t, svc, owner, usecase.BusinessViewer)

	raw, id, err := svc.CreateAPIKey(ctx, dev, "Checkout server")
	if err != nil {
		t.Fatal(err)
	}
	userID, env, found, err := pg.APIKeyLookup(ctx, keyHash(raw))
	if err != nil || !found || userID != owner.UserID || env != "sandbox" {
		t.Fatalf("the key does not sign in as its business: %s %s %v %v", userID, env, found, err)
	}
	keys, err := svc.APIKeys(ctx, owner)
	if err != nil || len(keys) != 1 || *keys[0].Name != "Checkout server" || *keys[0].Hint != raw[len(raw)-4:] || *keys[0].CreatedBy != "Bob" {
		t.Fatalf("unexpected keys: %+v, %v", keys, err)
	}

	_, _, err = svc.CreateAPIKey(ctx, viewer, "x")
	wantErr(t, "a viewer making a key", err, usecase.ErrForbidden)
	stranger, _ := signUp(t, svc)
	wantErr(t, "another business revoking it", svc.RevokeAPIKey(ctx, stranger, id), usecase.ErrNotFound)
	if err := svc.RevokeAPIKey(ctx, owner, id); err != nil {
		t.Fatal(err)
	}
	if _, _, found, _ := pg.APIKeyLookup(ctx, keyHash(raw)); found {
		t.Error("a revoked key still works")
	}
	for i := range usecase.MaxBusinessAPIKeys {
		if _, _, err := svc.CreateAPIKey(ctx, owner, "k"); err != nil {
			t.Fatalf("key %d: %v", i, err)
		}
	}
	_, _, err = svc.CreateAPIKey(ctx, owner, "one too many")
	wantErr(t, "one key too many", err, usecase.ErrTooManyKeys)
}

func TestBusiness_BusinessesAreSeparate(t *testing.T) {
	t.Parallel()
	ctx, svc := context.Background(), businessService(t, openTestDB(t))
	a, _ := signUp(t, svc)
	bob, _ := join(t, svc, a, usecase.BusinessDeveloper)
	b, _ := signUp(t, svc)

	team, err := svc.Team(ctx, b)
	if err != nil || len(team.Members) != 1 {
		t.Fatalf("B sees %d people, want 1: %v", len(team.Members), err)
	}
	wantErr(t, "B removing A's person", svc.RemoveMember(ctx, b, bob.MemberID), usecase.ErrNotFound)
	wantErr(t, "B changing A's person", svc.SetRole(ctx, b, bob.MemberID, usecase.BusinessViewer), usecase.ErrNotFound)
	_, _, err = svc.Invite(ctx, b, bob.Email, usecase.BusinessOwner)
	wantErr(t, "B inviting A's person", err, usecase.ErrDuplicateEmail)

	if _, _, err := svc.Invite(ctx, a, randomEmail(), usecase.BusinessViewer); err != nil {
		t.Fatal(err)
	}
	team, _ = svc.Team(ctx, a)
	wantErr(t, "B cancelling A's invite", svc.CancelInvite(ctx, b, team.Invites[0].ID), usecase.ErrNotFound)
}

func TestBusiness_RemovedPeopleAreOutAtOnce(t *testing.T) {
	t.Parallel()
	ctx, svc := context.Background(), businessService(t, openTestDB(t))
	owner, _ := signUp(t, svc)
	bob, bobToken := join(t, svc, owner, usecase.BusinessDeveloper)
	link, _, err := svc.Invite(ctx, owner, bob.Email, usecase.BusinessDeveloper)
	if err != nil {
		t.Fatal(err)
	}

	wantErr(t, "removing yourself", svc.RemoveMember(ctx, owner, owner.MemberID), usecase.ErrChangingYourself)
	wantErr(t, "demoting yourself", svc.SetRole(ctx, owner, owner.MemberID, usecase.BusinessViewer), usecase.ErrChangingYourself)
	if err := svc.RemoveMember(ctx, owner, bob.MemberID); err != nil {
		t.Fatal(err)
	}
	if id, _ := svc.Session(ctx, bobToken); id != nil {
		t.Error("still signed in after being removed")
	}
	_, err = svc.AcceptInvite(ctx, link, "Bob", goodPassword)
	wantErr(t, "their unused link", err, usecase.ErrInviteNotFound)
	_, _, err = svc.CreateAPIKey(ctx, bob, "late")
	wantErr(t, "a request already under way", err, usecase.ErrForbidden)
	if _, err := svc.SignUp(ctx, "Bob's own", "Bob", bob.Email, goodPassword); err != nil {
		t.Errorf("they should be free to start their own business: %v", err)
	}
}

func TestBusiness_AlwaysKeepsAnOwner(t *testing.T) {
	t.Parallel()
	ctx, svc := context.Background(), businessService(t, openTestDB(t))
	for range 4 {
		a, _ := signUp(t, svc)
		b, _ := join(t, svc, a, usecase.BusinessOwner)
		var wg sync.WaitGroup
		wg.Go(func() { _ = svc.RemoveMember(ctx, a, b.MemberID) })
		wg.Go(func() { _ = svc.RemoveMember(ctx, b, a.MemberID) })
		wg.Wait()
		team, err := svc.Team(ctx, a)
		if err != nil || len(team.Members) != 1 {
			t.Fatalf("%d owners left, want exactly 1: %v", len(team.Members), err)
		}
	}
}

func TestBusiness_StaffCanHandOverAnAccount(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc, pg := businessService(t, db), repo.NewPostgres(db)
	meta := usecase.AdminMutationMeta{AdminUserID: seedAdminUser(t, db), IPAddress: "203.0.113.5:1234"}
	email := randomEmail()

	tx, err := pg.BeginAdminMutationTx(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	id, err := tx.CreateCustomer(ctx, meta, email, "Old Customer")
	if err != nil {
		t.Fatal(err)
	}
	link, hash, expires, err := usecase.NewInviteToken()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tx.CreateOwnerLink(ctx, meta, id, hash, expires); err != nil || got != email {
		t.Fatalf("owner link: %q, %v", got, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	token, err := svc.AcceptInvite(ctx, link, "Ada", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if got := who(t, svc, token); got.UserID != id || got.Role != usecase.BusinessOwner {
		t.Errorf("unexpected owner: %+v", got)
	}
}
