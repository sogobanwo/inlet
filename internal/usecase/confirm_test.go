package usecase

import (
	"context"
	"errors"
	"testing"
)

func TestConfirmationPoller_TipErrorAbortsBeforeBeginningTx(t *testing.T) {
	wantErr := errors.New("tip boom")
	tips := &fakeChainTipReader{tipFunc: func(context.Context, string) (int64, error) { return 0, wantErr }}
	beginner := &fakeConfirmationTxBeginner{tx: &fakeConfirmationTx{}}
	p := NewConfirmationPoller(tips, beginner, testLog())

	err := p.PollChain(context.Background(), "chain-1", 1)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped %v, got %v", wantErr, err)
	}
	if beginner.calls != 0 {
		t.Fatalf("expected BeginConfirmationTx never called on tip error, got %d calls", beginner.calls)
	}
}

func TestConfirmationPoller_BeginTxErrorPropagates(t *testing.T) {
	wantErr := errors.New("begin boom")
	p := NewConfirmationPoller(&fakeChainTipReader{}, &fakeConfirmationTxBeginner{beginErr: wantErr}, testLog())

	err := p.PollChain(context.Background(), "chain-1", 1)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped %v, got %v", wantErr, err)
	}
}

func TestConfirmationPoller_PollErrorRollsBackNoCommit(t *testing.T) {
	wantErr := errors.New("poll boom")
	tx := &fakeConfirmationTx{pollFunc: func(context.Context, string, int64, int) ([]string, error) { return nil, wantErr }}
	p := NewConfirmationPoller(&fakeChainTipReader{}, &fakeConfirmationTxBeginner{tx: tx}, testLog())

	err := p.PollChain(context.Background(), "chain-1", 1)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped %v, got %v", wantErr, err)
	}
	if tx.committed {
		t.Fatal("must not commit when PollChain errors")
	}
	if !tx.rolledBack {
		t.Fatal("expected deferred Rollback to fire")
	}
}

func TestConfirmationPoller_CommitErrorPropagates(t *testing.T) {
	wantErr := errors.New("commit boom")
	tx := &fakeConfirmationTx{commitErr: wantErr}
	p := NewConfirmationPoller(&fakeChainTipReader{}, &fakeConfirmationTxBeginner{tx: tx}, testLog())

	err := p.PollChain(context.Background(), "chain-1", 1)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected wrapped %v, got %v", wantErr, err)
	}
}

func TestConfirmationPoller_SuccessCommits(t *testing.T) {
	tx := &fakeConfirmationTx{pollFunc: func(context.Context, string, int64, int) ([]string, error) { return []string{"id-1"}, nil }}
	tips := &fakeChainTipReader{tipFunc: func(context.Context, string) (int64, error) { return 100, nil }}
	p := NewConfirmationPoller(tips, &fakeConfirmationTxBeginner{tx: tx}, testLog())

	if err := p.PollChain(context.Background(), "chain-1", 1); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !tx.committed {
		t.Fatal("expected commit on success")
	}
}
