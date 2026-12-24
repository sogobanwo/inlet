package usecase_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/jes-labs/inlet/internal/usecase"
)

type cursorSpy struct{ heights []int64 }

func (c *cursorSpy) InitCursor(_ context.Context, _ string, height int64) (bool, error) {
	c.heights = append(c.heights, height)
	return true, nil
}

func TestApplyStartLedger(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	latest := func(context.Context) (int64, error) { return 500, nil }
	down := func(context.Context) (int64, error) { return 0, errors.New("horizon down") }

	for _, tc := range []struct {
		setting string
		latest  func(context.Context) (int64, error)
		want    []int64
		wantErr bool
	}{
		{"", latest, nil, false},
		{"100", latest, []int64{99}, false}, // the cursor sits just before the first ledger
		{"latest", latest, []int64{499}, false},
		{"latest", down, nil, true},
		{"0", latest, nil, true},
		{"newest", latest, nil, true},
	} {
		spy := &cursorSpy{}
		err := usecase.ApplyStartLedger(context.Background(), spy, "chain", tc.setting, tc.latest, log)
		require.Equal(t, tc.wantErr, err != nil, "setting %q: %v", tc.setting, err)
		require.Equal(t, tc.want, spy.heights, "setting %q", tc.setting)
	}
}
