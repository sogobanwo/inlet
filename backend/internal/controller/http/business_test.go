package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/usecase"
)

// fakeBusiness signs in whoever holds a token named after their role.
type fakeBusiness struct{}

func (fakeBusiness) SignUp(context.Context, string, string, string, string) (string, error) {
	return "t", nil
}
func (fakeBusiness) SignIn(_ context.Context, _, password, _ string) (usecase.SignInAnswer, error) {
	if password == "right" {
		return usecase.SignInAnswer{CodeToken: "c"}, nil
	}
	return usecase.SignInAnswer{}, usecase.ErrInvalidCredentials
}
func (fakeBusiness) ConfirmCode(_ context.Context, _, code string) (usecase.SignedIn, error) {
	if code != "123456" {
		return usecase.SignedIn{}, usecase.ErrWrongCode
	}
	return usecase.SignedIn{Token: "t", Device: "d"}, nil
}
func (fakeBusiness) ResendCode(context.Context, string) error     { return usecase.ErrCodeTooSoon }
func (fakeBusiness) ForgotPassword(context.Context, string) error { return nil }
func (fakeBusiness) Events(context.Context, usecase.BusinessIdentity) ([]entity.BusinessEvent, error) {
	return nil, nil
}
func (fakeBusiness) Session(_ context.Context, token string) (*usecase.BusinessIdentity, error) {
	if !usecase.BusinessRole(token).Valid() {
		return nil, nil
	}
	return &usecase.BusinessIdentity{MemberID: "m", UserID: "u", Role: usecase.BusinessRole(token)}, nil
}
func (fakeBusiness) SignOut(context.Context, string) error { return nil }
func (fakeBusiness) ChangePassword(context.Context, usecase.BusinessIdentity, string, string, string) error {
	return nil
}
func (fakeBusiness) Team(context.Context, usecase.BusinessIdentity) (entity.BusinessTeam, error) {
	return entity.BusinessTeam{}, nil
}
func (fakeBusiness) Invite(context.Context, usecase.BusinessIdentity, string, usecase.BusinessRole) error {
	return nil
}
func (fakeBusiness) CancelInvite(context.Context, usecase.BusinessIdentity, string) error {
	return nil
}
func (fakeBusiness) InviteDetails(context.Context, string) (entity.InviteDetails, error) {
	return entity.InviteDetails{}, usecase.ErrInviteNotFound
}
func (fakeBusiness) AcceptInvite(context.Context, string, string, string) (usecase.SignedIn, error) {
	return usecase.SignedIn{Token: "t"}, nil
}
func (fakeBusiness) SetRole(context.Context, usecase.BusinessIdentity, string, usecase.BusinessRole) error {
	return nil
}
func (fakeBusiness) RemoveMember(context.Context, usecase.BusinessIdentity, string) error {
	return nil
}
func (fakeBusiness) APIKeys(context.Context, usecase.BusinessIdentity) ([]entity.BusinessAPIKey, error) {
	return nil, nil
}
func (fakeBusiness) CreateAPIKey(context.Context, usecase.BusinessIdentity, string) (string, string, error) {
	return "k", "id", nil
}
func (fakeBusiness) RevokeAPIKey(context.Context, usecase.BusinessIdentity, string) error {
	return nil
}

func businessRouter() http.Handler {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	newBusinessHandlers(fakeBusiness{}).register(r)
	return r
}

func send(r http.Handler, method, path, token, ip, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("X-Inlet-Visitor-IP", ip)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func TestBusiness_WhatEachRoleMayDo(t *testing.T) {
	r := businessRouter()
	all, writers, owner := "owner developer viewer", "owner developer", "owner"
	for _, tc := range []struct{ method, path, allowed string }{
		{"GET", "/business/me", all},
		{"GET", "/business/team", all},
		{"GET", "/business/activity", all},
		{"GET", "/business/api-keys", all},
		{"POST", "/business/password", all},
		{"POST", "/business/signout", all},
		{"POST", "/business/api-keys", writers},
		{"DELETE", "/business/api-keys/1", writers},
		{"POST", "/business/invites", owner},
		{"DELETE", "/business/invites/1", owner},
		{"POST", "/business/members/1/role", owner},
		{"DELETE", "/business/members/1", owner},
	} {
		if got := send(r, tc.method, tc.path, "", "1", "{}").Code; got != http.StatusUnauthorized {
			t.Errorf("%s %s without a session: got %d, want 401", tc.method, tc.path, got)
		}
		if got := send(r, tc.method, tc.path, "inlet_sandbox_abc", "1", "{}").Code; got != http.StatusUnauthorized {
			t.Errorf("%s %s with an API key: got %d, want 401", tc.method, tc.path, got)
		}
		for _, role := range strings.Fields(all) {
			got := send(r, tc.method, tc.path, role, "1", "{}").Code
			if allowed := strings.Contains(tc.allowed, role); allowed != (got < 300) || (!allowed && got != http.StatusForbidden) {
				t.Errorf("%s %s as %s: got %d, allowed should be %v", tc.method, tc.path, role, got, allowed)
			}
		}
	}
}

func TestBusiness_PasswordThenCode(t *testing.T) {
	r := businessRouter()
	for _, tc := range []struct {
		path, body string
		status     int
		answer     string
	}{
		{"/business/signin", `{"email":"a@b.co","password":"right"}`, http.StatusAccepted, `{"code_token":"c"}`},
		{"/business/signup", `{}`, http.StatusAccepted, `{"code_token":"t"}`},
		{"/business/code", `{"token":"c","code":"000000"}`, http.StatusBadRequest, "isn't right"},
		{"/business/code", `{"token":"c","code":"123456"}`, http.StatusOK, `"device":"d"`},
		{"/business/code/resend", `{"token":"c"}`, http.StatusTooManyRequests, "Wait 30 seconds"},
		{"/business/forgot", `{"email":"a@b.co"}`, http.StatusNoContent, ""},
	} {
		rec := send(r, "POST", tc.path, "", "1", tc.body)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.answer) {
			t.Errorf("%s: got %d %s, want %d %s", tc.path, rec.Code, rec.Body, tc.status, tc.answer)
		}
	}
}

func TestBusiness_LimitsGuessing(t *testing.T) {
	r := businessRouter()
	body := `{"email":"Ada@example.com","password":"wrong"}`
	for i := range 10 {
		if got := send(r, "POST", "/business/signin", "", "1.1.1.1", body).Code; got != http.StatusUnauthorized {
			t.Fatalf("try %d: got %d, want 401", i+1, got)
		}
	}
	if got := send(r, "POST", "/business/signin", "", "1.1.1.1", strings.ToLower(body)).Code; got != http.StatusTooManyRequests {
		t.Fatalf("11th try: got %d, want 429", got)
	}
	if got := send(r, "POST", "/business/signin", "", "2.2.2.2", body).Code; got != http.StatusUnauthorized {
		t.Fatalf("the owner, from their own address: got %d, want 401 rather than locked out", got)
	}
	for range 10 {
		send(r, "POST", "/business/signup", "", "1.1.1.1", "{}")
	}
	if got := send(r, "POST", "/business/signup", "", "1.1.1.1", "{}").Code; got != http.StatusTooManyRequests {
		t.Fatalf("11th sign-up: got %d, want 429", got)
	}
}

func TestAPIKeyAuth_ReadOnlyCanLookButNotChange(t *testing.T) {
	r := gin.New()
	r.Use(APIKeyAuthMiddleware(func(context.Context, string) (*CustomerIdentity, error) {
		return &CustomerIdentity{UserID: "u", Environment: "sandbox", ReadOnly: true}, nil
	}))
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }
	r.GET("/x", ok)
	r.POST("/x", ok)
	r.DELETE("/x", ok)
	for method, want := range map[string]int{"GET": 200, "POST": 403, "DELETE": 403} {
		if got := send(r, method, "/x", "t", "1", "").Code; got != want {
			t.Errorf("%s: got %d, want %d", method, got, want)
		}
	}
}
