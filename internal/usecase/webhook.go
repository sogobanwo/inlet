package usecase

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"time"
)

// BackoffSchedule implements FR-WHK-4 / IMPLEMENTATION.md §8.
var BackoffSchedule = []time.Duration{
	1 * time.Minute,
	5 * time.Minute,
	30 * time.Minute,
	2 * time.Hour,
	12 * time.Hour,
}

// NextRetry returns the delay before attempt retryCount+1, or terminal=true
// once the schedule is exhausted (delivery_status -> 'failed').
func NextRetry(retryCount int) (delay time.Duration, terminal bool) {
	if retryCount >= len(BackoffSchedule) {
		return 0, true
	}
	return BackoffSchedule[retryCount], false
}

// Sign computes HMAC-SHA256(secret, "<ts>." + body), hex-encoded.
func Sign(secret string, ts int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%d.", ts)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// SignatureHeader renders the X-Inlet-Signature value. Receivers must verify
// the HMAC and reject |now - t| > 300s (IMPLEMENTATION.md §8).
func SignatureHeader(secret string, ts int64, body []byte) string {
	return fmt.Sprintf("t=%d, v1=%s", ts, Sign(secret, ts, body))
}

type DispatchResult int

const (
	DispatchNone DispatchResult = iota
	DispatchDelivered
	DispatchRetried
	DispatchFailedTerminal
)

// WebhookDispatchTx is one atomic claim-and-deliver cycle: SELECT ... FOR
// UPDATE SKIP LOCKED, the HTTP delivery attempt, and the resulting status
// update, all inside one DB transaction — the row stays locked for the
// transaction's lifetime, so no other replica can claim it mid-delivery.
type WebhookDispatchTx interface {
	ClaimAndDeliver(ctx context.Context) (DispatchResult, error)
	Commit() error
	Rollback() error
}

type WebhookDispatchTxBeginner interface {
	BeginWebhookDispatchTx(ctx context.Context) (WebhookDispatchTx, error)
}

// WebhookDispatcher drains the due-webhook queue one short transaction at a
// time — bounding lock hold time to a single HTTP call rather than an
// entire batch, so one slow/dead endpoint can't stall others (WHK-2).
type WebhookDispatcher struct {
	txs WebhookDispatchTxBeginner
	log *slog.Logger
}

func NewWebhookDispatcher(txs WebhookDispatchTxBeginner, log *slog.Logger) *WebhookDispatcher {
	return &WebhookDispatcher{txs: txs, log: log}
}

// RunOnce drains every currently-due event, one claim-transaction at a
// time, until the queue is empty.
func (d *WebhookDispatcher) RunOnce(ctx context.Context) (delivered, retried, failedTerminal int, err error) {
	for {
		tx, err := d.txs.BeginWebhookDispatchTx(ctx)
		if err != nil {
			return delivered, retried, failedTerminal, err
		}

		result, err := tx.ClaimAndDeliver(ctx)
		if err != nil {
			_ = tx.Rollback()
			return delivered, retried, failedTerminal, err
		}
		if result == DispatchNone {
			_ = tx.Rollback()
			return delivered, retried, failedTerminal, nil
		}
		if err := tx.Commit(); err != nil {
			return delivered, retried, failedTerminal, err
		}

		switch result {
		case DispatchDelivered:
			delivered++
		case DispatchRetried:
			retried++
		case DispatchFailedTerminal:
			failedTerminal++
		}
	}
}
