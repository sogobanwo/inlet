package usecase

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/jes-labs/wsp/internal/entity"
	"github.com/jes-labs/wsp/internal/repo"
)

func s(v string) *string { return &v }

// TestResolveRoutePrecedence encodes FR-ING-3 as an executable contract.
func TestResolveRoutePrecedence(t *testing.T) {
	const acct = "acct-1"
	wildcard := entity.DepositRoute{ID: "route-wildcard", MonitoredAccountID: acct, Active: true}
	exact := entity.DepositRoute{ID: "route-1001", MonitoredAccountID: acct, MemoType: s("id"), Memo: s("1001"), Active: true}
	inactive := entity.DepositRoute{ID: "route-dead", MonitoredAccountID: acct, MemoType: s("id"), Memo: s("2002"), Active: false}

	mem := &repo.MemoryRoutes{Routes: []entity.DepositRoute{wildcard, exact, inactive}}
	in := NewIngest(mem, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()

	cases := []struct {
		name           string
		memoType, memo *string
		want           *string
	}{
		{"exact pair beats wildcard", s("id"), s("1001"), s("route-1001")},
		{"no memo -> wildcard only", nil, nil, s("route-wildcard")},
		{"unknown memo -> wildcard", s("id"), s("9999"), s("route-wildcard")},
		{"inactive exact is skipped -> wildcard", s("id"), s("2002"), s("route-wildcard")},
		{"type mismatch is not a match -> wildcard", s("text"), s("1001"), s("route-wildcard")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := in.ResolveRoute(ctx, acct, tc.memoType, tc.memo)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("got %v want %v", deref(got), deref(tc.want))
			}
		})
	}
}

// TestResolveRouteUnrouted proves nil-without-error: record-first (FR-ING-2).
func TestResolveRouteUnrouted(t *testing.T) {
	mem := &repo.MemoryRoutes{Routes: []entity.DepositRoute{
		{ID: "route-1001", MonitoredAccountID: "acct-1", MemoType: s("id"), Memo: s("1001"), Active: true},
	}}
	in := NewIngest(mem, slog.New(slog.NewTextHandler(io.Discard, nil)))

	got, err := in.ResolveRoute(context.Background(), "acct-1", s("id"), s("8888"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Fatalf("expected unrouted (nil), got %s", *got)
	}
}

func deref(p *string) string {
	if p == nil {
		return "<nil>"
	}
	return *p
}
