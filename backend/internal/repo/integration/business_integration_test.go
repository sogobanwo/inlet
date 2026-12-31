//go:build integration

package repo_test

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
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
	svc, err := usecase.NewBusinessService(repo.NewPostgres(db), usecase.Emails{PublicURL: "https://inlet.example"})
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

// lastEmail is the newest email to someone. No worker runs, so none are sent.
func lastEmail(t *testing.T, db *sql.DB, to string) (subject, text string) {
	t.Helper()
	if err := db.QueryRow(`SELECT subject, body_text FROM email_outbox WHERE to_email = $1 ORDER BY created_at DESC LIMIT 1`, to).Scan(&subject, &text); err != nil {
		t.Fatalf("no email to %s: %v", to, err)
	}
	return subject, text
}

func emailedCode(t *testing.T, db *sql.DB, to string) string {
	t.Helper()
	_, text := lastEmail(t, db, to)
	code := regexp.MustCompile(`(?m)^\d{6}$`).FindString(text)
	if code == "" {
		t.Fatalf("no code in: %s", text)
	}
	return code
}

func emailedLink(t *testing.T, db *sql.DB, to string) string {
	t.Helper()
	_, text := lastEmail(t, db, to)
	m := regexp.MustCompile(`https://inlet\.example/join#([0-9a-f]{64})`).FindStringSubmatch(text)
	if m == nil {
		t.Fatalf("no link in: %s", text)
	}
	return m[1]
}

func signUpAs(t *testing.T, db *sql.DB, svc *usecase.BusinessService, email string) (usecase.BusinessIdentity, usecase.SignedIn) {
	t.Helper()
	codeToken, err := svc.SignUp(context.Background(), "Kite Shop", "Ada", email, goodPassword)
	if err != nil {
		t.Fatalf("sign up: %v", err)
	}
	in, err := svc.ConfirmCode(context.Background(), codeToken, emailedCode(t, db, email))
	if err != nil {
		t.Fatalf("confirm: %v", err)
	}
	return who(t, svc, in.Token), in
}

func signUp(t *testing.T, db *sql.DB, svc *usecase.BusinessService) (usecase.BusinessIdentity, string) {
	t.Helper()
	id, in := signUpAs(t, db, svc, randomEmail())
	return id, in.Token
}

func join(t *testing.T, db *sql.DB, svc *usecase.BusinessService, owner usecase.BusinessIdentity, role usecase.BusinessRole) (usecase.BusinessIdentity, string) {
	t.Helper()
	email := randomEmail()
	if err := svc.Invite(context.Background(), owner, email, role); err != nil {
		t.Fatalf("invite: %v", err)
	}
	in, err := svc.AcceptInvite(context.Background(), emailedLink(t, db, email), "Bob", goodPassword)
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	return who(t, svc, in.Token), in.Token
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
	email := randomEmail()

	codeToken, err := svc.SignUp(ctx, "Kite Shop", "Ada", email, goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	var early int
	if err := db.QueryRow(`SELECT count(*) FROM users WHERE email = $1`, email).Scan(&early); err != nil || early != 0 {
		t.Fatalf("no account may exist before the email is confirmed: %d, %v", early, err)
	}
	_, err = svc.SignIn(ctx, email, goodPassword, "")
	wantErr(t, "signing in before confirming", err, usecase.ErrInvalidCredentials)
	code := emailedCode(t, db, email)
	in, err := svc.ConfirmCode(ctx, codeToken, " "+code[:3]+" "+code[3:])
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.ConfirmCode(ctx, codeToken, code)
	wantErr(t, "the same code again", err, usecase.ErrCodeEnded)
	owner := who(t, svc, in.Token)
	if owner.Role != usecase.BusinessOwner || owner.BusinessName != "Kite Shop" {
		t.Fatalf("unexpected owner: %+v", owner)
	}

	var plain int
	if err := db.QueryRow(`SELECT count(*) FROM business_members m JOIN business_sessions s ON s.member_id = m.id JOIN business_devices d ON d.member_id = m.id
		WHERE m.id = $1 AND (m.password_hash NOT LIKE '$2a$%' OR s.token_hash = $2 OR d.token_hash = $3)`, owner.MemberID, in.Token, in.Device).Scan(&plain); err != nil || plain != 0 {
		t.Fatalf("a password, session or device was stored readable: %d, %v", plain, err)
	}

	_, err = svc.SignUp(ctx, "Other", "Eve", randomEmail(), "short")
	wantErr(t, "short password", err, usecase.ErrWeakPassword)
	_, err = svc.SignUp(ctx, "Win at https://evil.example", "Eve", randomEmail(), goodPassword)
	wantErr(t, "a link as a name", err, usecase.ErrInvalidName)
	_, err = svc.SignIn(ctx, owner.Email, "not the password", in.Device)
	wantErr(t, "wrong password", err, usecase.ErrInvalidCredentials)
	_, err = svc.SignIn(ctx, randomEmail(), goodPassword, "")
	wantErr(t, "unknown email", err, usecase.ErrInvalidCredentials)

	known, err := svc.SignIn(ctx, email, goodPassword, in.Device)
	if err != nil || known.Token == "" || known.CodeToken != "" {
		t.Fatalf("a known device should not need a code: %+v, %v", known, err)
	}
	stranger, strangerIn := signUpAs(t, db, svc, randomEmail())
	fresh, err := svc.SignIn(ctx, email, goodPassword, strangerIn.Device)
	if err != nil || fresh.Token != "" || fresh.CodeToken == "" {
		t.Fatalf("someone else's device must need a code: %+v, %v", fresh, err)
	}
	second, err := svc.ConfirmCode(ctx, fresh.CodeToken, emailedCode(t, db, email))
	if err != nil || who(t, svc, second.Token).MemberID != owner.MemberID || stranger.MemberID == owner.MemberID {
		t.Fatalf("the code did not sign them in: %v", err)
	}
	if subject, _ := lastEmail(t, db, email); subject != "New sign-in to your Inlet account" {
		t.Errorf("a new device should be reported, got %q", subject)
	}

	wantErr(t, "wrong current password", svc.ChangePassword(ctx, owner, in.Token, "nope", "another good one"), usecase.ErrWrongPassword)
	if err := svc.ChangePassword(ctx, owner, in.Token, goodPassword, "another good one"); err != nil {
		t.Fatal(err)
	}
	if subject, _ := lastEmail(t, db, email); subject != "Your Inlet password was changed" {
		t.Errorf("a new password should be reported, got %q", subject)
	}
	if id, _ := svc.Session(ctx, second.Token); id != nil {
		t.Error("changing the password must sign out other sessions")
	}
	if again, err := svc.SignIn(ctx, email, "another good one", second.Device); err != nil || again.CodeToken == "" {
		t.Errorf("changing the password must forget devices: %+v, %v", again, err)
	}
	who(t, svc, in.Token)
	if err := svc.SignOut(ctx, in.Token); err != nil {
		t.Fatal(err)
	}
	if id, _ := svc.Session(ctx, in.Token); id != nil {
		t.Error("still signed in after signing out")
	}
}

func TestBusiness_CodesCannotBeGuessed(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	email := randomEmail()
	token, err := svc.SignUp(ctx, "Kite Shop", "Ada", email, goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	code := emailedCode(t, db, email)
	wrong := "000000"
	if code == wrong {
		wrong = "000001"
	}
	wantErr(t, "asking again at once", svc.ResendCode(ctx, token), usecase.ErrCodeTooSoon)
	var wg sync.WaitGroup
	for range usecase.MaxCodeAttempts {
		wg.Go(func() {
			_, err := svc.ConfirmCode(ctx, token, wrong)
			wantErr(t, "a wrong code", err, usecase.ErrWrongCode)
		})
	}
	wg.Wait()
	_, err = svc.ConfirmCode(ctx, token, code)
	wantErr(t, "the right code after too many tries", err, usecase.ErrCodeEnded)
	wantErr(t, "a new code after too many tries", svc.ResendCode(ctx, token), usecase.ErrCodeEnded)

	for range usecase.MaxCodesPerHour - 1 {
		if token, err = svc.SignUp(ctx, "Kite Shop", "Ada", email, goodPassword); err != nil {
			t.Fatal(err)
		}
	}
	_, err = svc.SignUp(ctx, "Kite Shop", "Ada", email, goodPassword)
	wantErr(t, "too many codes in an hour", err, usecase.ErrTooManyCodes)

	last := emailedCode(t, db, email)
	if _, err := db.Exec(`UPDATE business_codes SET expires_at = now() - interval '1 second' WHERE email = $1`, email); err != nil {
		t.Fatal(err)
	}
	_, err = svc.ConfirmCode(ctx, token, last)
	wantErr(t, "an expired code", err, usecase.ErrCodeEnded)
}

func TestBusiness_ResendReplacesTheCode(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	email := randomEmail()
	token, err := svc.SignUp(ctx, "Kite Shop", "Ada", email, goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	later := func() {
		if _, err := db.Exec(`UPDATE business_codes SET sent_at = now() - interval '1 minute' WHERE email = $1`, email); err != nil {
			t.Fatal(err)
		}
	}
	old := emailedCode(t, db, email)
	later()
	if err := svc.ResendCode(ctx, token); err != nil {
		t.Fatal(err)
	}
	code := emailedCode(t, db, email)
	if old != code {
		_, err = svc.ConfirmCode(ctx, token, old)
		wantErr(t, "the replaced code", err, usecase.ErrWrongCode)
	}
	if _, err := svc.ConfirmCode(ctx, token, code); err != nil {
		t.Fatal(err)
	}
}

func TestBusiness_SignUpNeverSaysAnEmailIsTaken(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	owner, _ := signUp(t, db, svc)
	token, err := svc.SignUp(ctx, "Other", "Eve", " "+strings.ToUpper(owner.Email)+" ", goodPassword)
	if err != nil || token == "" {
		t.Fatalf("the answer must look like any other: %q, %v", token, err)
	}
	if subject, _ := lastEmail(t, db, owner.Email); subject != "You already have an Inlet account" {
		t.Errorf("only the owner should be told, got %q", subject)
	}
	_, err = svc.ConfirmCode(ctx, token, "123456")
	wantErr(t, "any code", err, usecase.ErrWrongCode)
	if answer, err := svc.SignIn(ctx, owner.Email, goodPassword, ""); err != nil || answer.CodeToken == "" {
		t.Errorf("their own sign-in must still work: %v", err)
	}
}

func TestBusiness_ForgotPassword(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	owner, _ := signUp(t, db, svc)
	bob, bobToken := join(t, db, svc, owner, usecase.BusinessViewer)

	nobody := randomEmail()
	if err := svc.ForgotPassword(ctx, nobody); err != nil {
		t.Errorf("it must not say that nobody has this email: %v", err)
	}
	var sent int
	if err := db.QueryRow(`SELECT count(*) FROM email_outbox WHERE to_email = $1`, nobody).Scan(&sent); err != nil || sent != 0 {
		t.Errorf("sent %d emails to a stranger: %v", sent, err)
	}

	if err := svc.ForgotPassword(ctx, bob.Email); err != nil {
		t.Fatal(err)
	}
	if team, _ := svc.Team(ctx, owner); len(team.Invites) != 0 {
		t.Error("a new-password link is not an invite, and must not show as one")
	}
	link := emailedLink(t, db, bob.Email)
	in, err := svc.AcceptInvite(ctx, link, "", "a brand new password")
	if err != nil {
		t.Fatal(err)
	}
	if got := who(t, svc, in.Token); got.MemberID != bob.MemberID || got.Role != usecase.BusinessViewer || got.Name != "Bob" {
		t.Errorf("only the password should change, got %+v", got)
	}
	if id, _ := svc.Session(ctx, bobToken); id != nil {
		t.Error("the old session must end")
	}
	_, err = svc.AcceptInvite(ctx, link, "", "yet another password")
	wantErr(t, "the link again", err, usecase.ErrInviteNotFound)
	_, err = svc.SignIn(ctx, bob.Email, goodPassword, "")
	wantErr(t, "the old password", err, usecase.ErrInvalidCredentials)
}

func TestBusiness_InvitesWorkOnce(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	owner, _ := signUp(t, db, svc)
	email := randomEmail()

	if err := svc.Invite(ctx, owner, email, usecase.BusinessViewer); err != nil {
		t.Fatal(err)
	}
	old := emailedLink(t, db, email)
	if err := svc.Invite(ctx, owner, email, usecase.BusinessDeveloper); err != nil {
		t.Fatal(err)
	}
	link := emailedLink(t, db, email)
	_, err := svc.InviteDetails(ctx, old)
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
	wantErr(t, "inviting someone already in", svc.Invite(ctx, owner, email, usecase.BusinessOwner), usecase.ErrAlreadyInTeam)

	late := randomEmail()
	if err := svc.Invite(ctx, owner, late, usecase.BusinessViewer); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE business_invites SET expires_at = now() - interval '1 second' WHERE user_id = $1`, owner.UserID); err != nil {
		t.Fatal(err)
	}
	_, err = svc.AcceptInvite(ctx, emailedLink(t, db, late), "Bob", goodPassword)
	wantErr(t, "an expired link", err, usecase.ErrInviteNotFound)
}

func TestBusiness_ActivityShowsWhoDidWhat(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	owner, _ := signUp(t, db, svc)
	bob, _ := join(t, db, svc, owner, usecase.BusinessDeveloper)
	_, id, err := svc.CreateAPIKey(ctx, bob, "Checkout server")
	if err != nil {
		t.Fatal(err)
	}
	if subject, text := lastEmail(t, db, owner.Email); subject != "API key created for Kite Shop" || !strings.Contains(text, bob.Email) {
		t.Errorf("owners should hear about new keys, got %q", subject)
	}
	if err := svc.RevokeAPIKey(ctx, owner, id); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetRole(ctx, owner, bob.MemberID, usecase.BusinessViewer); err != nil {
		t.Fatal(err)
	}
	if err := svc.RemoveMember(ctx, owner, bob.MemberID); err != nil {
		t.Fatal(err)
	}
	events, err := svc.Events(ctx, owner)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range events {
		got = append(got, e.Action)
	}
	want := "team.removed team.role_changed key.revoked key.created team.joined team.invited business.created"
	if strings.Join(got, " ") != want {
		t.Errorf("got  %v\nwant %s", got, want)
	}
	if e := events[3]; e.ActorEmail != bob.Email || e.Detail != "Checkout server" {
		t.Errorf("the key should be Bob's, even now they have left: %+v", e)
	}
	other, _ := signUp(t, db, svc)
	if events, _ := svc.Events(ctx, other); len(events) != 1 {
		t.Errorf("another business sees %d events, want only its own", len(events))
	}
}

func TestBusiness_KeysAuthenticateAndRevoke(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc, pg := businessService(t, db), repo.NewPostgres(db)
	owner, _ := signUp(t, db, svc)
	dev, _ := join(t, db, svc, owner, usecase.BusinessDeveloper)
	viewer, _ := join(t, db, svc, owner, usecase.BusinessViewer)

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
	stranger, _ := signUp(t, db, svc)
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
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	a, _ := signUp(t, db, svc)
	bob, _ := join(t, db, svc, a, usecase.BusinessDeveloper)
	b, _ := signUp(t, db, svc)

	team, err := svc.Team(ctx, b)
	if err != nil || len(team.Members) != 1 {
		t.Fatalf("B sees %d people, want 1: %v", len(team.Members), err)
	}
	wantErr(t, "B removing A's person", svc.RemoveMember(ctx, b, bob.MemberID), usecase.ErrNotFound)
	wantErr(t, "B changing A's person", svc.SetRole(ctx, b, bob.MemberID, usecase.BusinessViewer), usecase.ErrNotFound)
	wantErr(t, "B inviting A's person", svc.Invite(ctx, b, bob.Email, usecase.BusinessOwner), usecase.ErrDuplicateEmail)

	if err := svc.Invite(ctx, a, randomEmail(), usecase.BusinessViewer); err != nil {
		t.Fatal(err)
	}
	team, _ = svc.Team(ctx, a)
	wantErr(t, "B cancelling A's invite", svc.CancelInvite(ctx, b, team.Invites[0].ID), usecase.ErrNotFound)
}

func TestBusiness_RemovedPeopleAreOutAtOnce(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	owner, _ := signUp(t, db, svc)
	bob, bobToken := join(t, db, svc, owner, usecase.BusinessDeveloper)
	if err := svc.ForgotPassword(ctx, bob.Email); err != nil {
		t.Fatal(err)
	}
	link := emailedLink(t, db, bob.Email)

	wantErr(t, "removing yourself", svc.RemoveMember(ctx, owner, owner.MemberID), usecase.ErrChangingYourself)
	wantErr(t, "demoting yourself", svc.SetRole(ctx, owner, owner.MemberID, usecase.BusinessViewer), usecase.ErrChangingYourself)
	if err := svc.RemoveMember(ctx, owner, bob.MemberID); err != nil {
		t.Fatal(err)
	}
	if id, _ := svc.Session(ctx, bobToken); id != nil {
		t.Error("still signed in after being removed")
	}
	_, err := svc.AcceptInvite(ctx, link, "Bob", goodPassword)
	wantErr(t, "their unused link", err, usecase.ErrInviteNotFound)
	_, _, err = svc.CreateAPIKey(ctx, bob, "late")
	wantErr(t, "a request already under way", err, usecase.ErrForbidden)
	if own, _ := signUpAs(t, db, svc, bob.Email); own.UserID == owner.UserID {
		t.Error("they should be free to start their own business")
	}

	// The founder too, though the business was under their email until now.
	carol, _ := join(t, db, svc, owner, usecase.BusinessOwner)
	if err := svc.RemoveMember(ctx, carol, owner.MemberID); err != nil {
		t.Fatal(err)
	}
	if own, _ := signUpAs(t, db, svc, owner.Email); own.UserID == owner.UserID {
		t.Error("a removed founder must not get back in by signing up")
	}
}

func TestBusiness_AlwaysKeepsAnOwner(t *testing.T) {
	t.Parallel()
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	for range 4 {
		a, _ := signUp(t, db, svc)
		b, _ := join(t, db, svc, a, usecase.BusinessOwner)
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
	other := randomEmail()
	otherID, err := tx.CreateCustomer(ctx, meta, other, "Signs Up Alone")
	if err != nil {
		t.Fatal(err)
	}
	link, hash, expires, err := usecase.NewInviteToken()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := tx.CreateOwnerLink(ctx, meta, id, hash, expires, func(to string) usecase.Email {
		return usecase.Emails{PublicURL: "https://inlet.example"}.OwnerLink(to, link)
	}); err != nil || got != email {
		t.Fatalf("owner link: %q, %v", got, err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	in, err := svc.AcceptInvite(ctx, emailedLink(t, db, email), "Ada", goodPassword)
	if err != nil {
		t.Fatal(err)
	}
	if got := who(t, svc, in.Token); got.UserID != id || got.Role != usecase.BusinessOwner {
		t.Errorf("unexpected owner: %+v", got)
	}
	if got, _ := signUpAs(t, db, svc, other); got.UserID != otherID {
		t.Error("signing up with the confirmed email should open the account staff made")
	}
}

type countingSender struct{ sent map[string]int }

func (c *countingSender) SendEmail(_ context.Context, _ string, e usecase.Email) error {
	c.sent[e.To]++
	return nil
}

// Not parallel: it sends whatever is waiting, which other tests read from.
func TestBusiness_EmailsAreSentOnceThenCleared(t *testing.T) {
	ctx, db := context.Background(), openTestDB(t)
	svc := businessService(t, db)
	email := randomEmail()
	if _, err := svc.SignUp(ctx, "Kite Shop", "Ada", email, goodPassword); err != nil {
		t.Fatal(err)
	}
	sender := &countingSender{sent: map[string]int{}}
	mailer := usecase.NewMailer(repo.NewPostgres(db), sender, testLogger())
	for {
		var due int
		if err := db.QueryRow(`SELECT count(*) FROM email_outbox WHERE status = 'pending' AND next_attempt_at <= now() AND expires_at > now()`).Scan(&due); err != nil {
			t.Fatal(err)
		}
		if due == 0 {
			break
		}
		if err := mailer.RunOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if sender.sent[email] != 1 {
		t.Errorf("sent %d times, want 1", sender.sent[email])
	}
	var status, body string
	if err := db.QueryRow(`SELECT status, body_text || body_html FROM email_outbox WHERE to_email = $1`, email).Scan(&status, &body); err != nil || status != "sent" || body != "" {
		t.Errorf("a sent email must not keep its code: %s %q %v", status, body, err)
	}
}
