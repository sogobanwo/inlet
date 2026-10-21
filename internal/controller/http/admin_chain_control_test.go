package http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/jes-labs/inlet/internal/usecase"
)

func callHaltChain(t *testing.T, tx *fakeAdminMutationTx, id string, body []byte, identity *usecase.AdminIdentity) (int, string) {
	t.Helper()
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: tx}}
	c, rec := newGinTestContext(http.MethodPost, "/admin/chains/"+id+"/halt", body)
	c.Params = gin.Params{gin.Param{Key: "id", Value: id}}
	if identity != nil {
		withAdminIdentity(c, identity)
	}
	h.haltChain(c)
	return rec.Code, rec.Body.String()
}

func callResumeChain(t *testing.T, tx *fakeAdminMutationTx, id string, identity *usecase.AdminIdentity) (int, string) {
	t.Helper()
	h := &AdminHandlers{Tx: &fakeAdminMutationTxBeginner{tx: tx}}
	c, rec := newGinTestContext(http.MethodPost, "/admin/chains/"+id+"/resume", nil)
	c.Params = gin.Params{gin.Param{Key: "id", Value: id}}
	if identity != nil {
		withAdminIdentity(c, identity)
	}
	h.resumeChain(c)
	return rec.Code, rec.Body.String()
}

func TestHaltChain_Success_Returns204AndPassesArgsThrough(t *testing.T) {
	var gotAdmin, gotChain, gotReason string
	tx := &fakeAdminMutationTx{haltChainFn: func(_ context.Context, meta usecase.AdminMutationMeta, chainID, reason string) error {
		gotAdmin, gotChain, gotReason = meta.AdminUserID, chainID, reason
		return nil
	}}

	code, _ := callHaltChain(t, tx, "chain-1", []byte(`{"reason":"node maintenance"}`), &usecase.AdminIdentity{AdminUserID: "admin-1"})

	if code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", code)
	}
	if gotAdmin != "admin-1" || gotChain != "chain-1" || gotReason != "node maintenance" {
		t.Fatalf("unexpected args: admin=%q chain=%q reason=%q", gotAdmin, gotChain, gotReason)
	}
}

func TestHaltChain_MissingIdentity_Returns401(t *testing.T) {
	called := false
	tx := &fakeAdminMutationTx{haltChainFn: func(context.Context, usecase.AdminMutationMeta, string, string) error {
		called = true
		return nil
	}}

	code, _ := callHaltChain(t, tx, "chain-1", []byte(`{"reason":"x"}`), nil)

	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", code)
	}
	if called {
		t.Fatal("HaltChain must not be reached without an identity")
	}
}

func TestHaltChain_InvalidJSON_Returns400AndNeverMutates(t *testing.T) {
	called := false
	tx := &fakeAdminMutationTx{haltChainFn: func(context.Context, usecase.AdminMutationMeta, string, string) error {
		called = true
		return nil
	}}

	code, _ := callHaltChain(t, tx, "chain-1", []byte(`{bad`), &usecase.AdminIdentity{AdminUserID: "admin-1"})

	if code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", code)
	}
	if called {
		t.Fatal("HaltChain must not be reached with an unparseable body")
	}
}

// An empty body is not a handler-level error: the reason rule lives in one
// place (the mutation), and the handler maps its error to 400.
func TestHaltChain_EmptyBody_DelegatesReasonValidationToTheMutation(t *testing.T) {
	gotReason := "unset"
	tx := &fakeAdminMutationTx{haltChainFn: func(_ context.Context, _ usecase.AdminMutationMeta, _, reason string) error {
		gotReason = reason
		return usecase.ErrHaltReasonRequired
	}}

	code, _ := callHaltChain(t, tx, "chain-1", nil, &usecase.AdminIdentity{AdminUserID: "admin-1"})

	if code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", code)
	}
	if gotReason != "" {
		t.Fatalf("expected the mutation to receive an empty reason, got %q", gotReason)
	}
}

func TestHaltChain_ErrorMapping(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"reason required", usecase.ErrHaltReasonRequired, http.StatusBadRequest},
		{"chain not found", usecase.ErrChainNotFound, http.StatusNotFound},
		{"already halted", usecase.ErrChainAlreadyHalted, http.StatusConflict},
		{"wrapped sentinel still maps", fmt.Errorf("halt: %w", usecase.ErrChainNotFound), http.StatusNotFound},
		{"unexpected error", errors.New("boom: connection refused"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := &fakeAdminMutationTx{haltChainFn: func(context.Context, usecase.AdminMutationMeta, string, string) error {
				return tc.err
			}}

			code, body := callHaltChain(t, tx, "chain-1", []byte(`{"reason":"x"}`), &usecase.AdminIdentity{AdminUserID: "admin-1"})

			if code != tc.want {
				t.Fatalf("expected %d, got %d (body %s)", tc.want, code, body)
			}
			if tc.want == http.StatusInternalServerError && strings.Contains(body, "boom") {
				t.Fatalf("internal error text leaked to the client: %s", body)
			}
		})
	}
}

// --- resume ---

func TestResumeChain_Success_Returns204AndPassesArgsThrough(t *testing.T) {
	var gotAdmin, gotChain string
	tx := &fakeAdminMutationTx{resumeChainFn: func(_ context.Context, meta usecase.AdminMutationMeta, chainID string) error {
		gotAdmin, gotChain = meta.AdminUserID, chainID
		return nil
	}}

	code, _ := callResumeChain(t, tx, "chain-1", &usecase.AdminIdentity{AdminUserID: "admin-1"})

	if code != http.StatusNoContent {
		t.Fatalf("expected 204, got %d", code)
	}
	if gotAdmin != "admin-1" || gotChain != "chain-1" {
		t.Fatalf("unexpected args: admin=%q chain=%q", gotAdmin, gotChain)
	}
}

func TestResumeChain_MissingIdentity_Returns401(t *testing.T) {
	called := false
	tx := &fakeAdminMutationTx{resumeChainFn: func(context.Context, usecase.AdminMutationMeta, string) error {
		called = true
		return nil
	}}

	code, _ := callResumeChain(t, tx, "chain-1", nil)

	if code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", code)
	}
	if called {
		t.Fatal("ResumeChain must not be reached without an identity")
	}
}

func TestResumeChain_ErrorMapping(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"chain not found", usecase.ErrChainNotFound, http.StatusNotFound},
		{"not halted", usecase.ErrChainNotHalted, http.StatusConflict},
		{"wrapped sentinel still maps", fmt.Errorf("resume: %w", usecase.ErrChainNotHalted), http.StatusConflict},
		{"unexpected error", errors.New("boom: connection refused"), http.StatusInternalServerError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx := &fakeAdminMutationTx{resumeChainFn: func(context.Context, usecase.AdminMutationMeta, string) error {
				return tc.err
			}}

			code, body := callResumeChain(t, tx, "chain-1", &usecase.AdminIdentity{AdminUserID: "admin-1"})

			if code != tc.want {
				t.Fatalf("expected %d, got %d (body %s)", tc.want, code, body)
			}
			if tc.want == http.StatusInternalServerError && strings.Contains(body, "boom") {
				t.Fatalf("internal error text leaked to the client: %s", body)
			}
		})
	}
}
