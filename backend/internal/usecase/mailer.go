package usecase

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// ErrEmailRefused marks an email that would be refused however often it is sent.
var ErrEmailRefused = errors.New("email refused")

// QueuedEmail is one row of the outbox. ID is also the idempotency key, so a
// retry after a lost answer can't send it twice.
type QueuedEmail struct {
	ID       string
	Attempts int
	Email
}

type EmailSender interface {
	SendEmail(ctx context.Context, id string, e Email) error
}

type EmailOutbox interface {
	ClaimEmails(ctx context.Context) ([]QueuedEmail, error)
	EmailSent(ctx context.Context, id string) error
	EmailFailed(ctx context.Context, id, reason string) error
	RetryEmail(ctx context.Context, id, reason string, at time.Time) error
	// TidyEmails gives up on expired emails, says how many, and clears old ones.
	TidyEmails(ctx context.Context) (expired int64, err error)
}

// Mailer sends queued emails until its context ends.
type Mailer struct {
	outbox EmailOutbox
	sender EmailSender
	log    *slog.Logger
}

func NewMailer(outbox EmailOutbox, sender EmailSender, log *slog.Logger) *Mailer {
	return &Mailer{outbox: outbox, sender: sender, log: log}
}

func (m *Mailer) Run(ctx context.Context) {
	send, tidy := time.NewTicker(time.Second), time.NewTicker(time.Minute)
	defer send.Stop()
	defer tidy.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-send.C:
			if err := m.RunOnce(ctx); err != nil && ctx.Err() == nil {
				m.log.Error("send emails", "err", err)
			}
		case <-tidy.C:
			expired, err := m.outbox.TidyEmails(ctx)
			if err != nil && ctx.Err() == nil {
				m.log.Error("tidy emails", "err", err)
			}
			if expired > 0 {
				m.log.Error("emails expired before they could be sent", "count", expired)
			}
		}
	}
}

// RunOnce sends what is due. Logs carry the email's ID, never its address or text.
func (m *Mailer) RunOnce(ctx context.Context) error {
	due, err := m.outbox.ClaimEmails(ctx)
	if err != nil {
		return err
	}
	for _, e := range due {
		sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		sendErr := m.sender.SendEmail(sendCtx, e.ID, e.Email)
		cancel()
		switch {
		case sendErr == nil:
			err = errors.Join(err, m.outbox.EmailSent(ctx, e.ID))
		case errors.Is(sendErr, ErrEmailRefused):
			m.log.Error("email refused", "id", e.ID, "err", sendErr)
			err = errors.Join(err, m.outbox.EmailFailed(ctx, e.ID, sendErr.Error()))
		default:
			m.log.Warn("email will be retried", "id", e.ID, "attempt", e.Attempts, "err", sendErr)
			err = errors.Join(err, m.outbox.RetryEmail(ctx, e.ID, sendErr.Error(), time.Now().Add(emailBackoff(e.Attempts))))
		}
	}
	return err
}

// emailBackoff waits 5, 10, 20… seconds, up to 10 minutes. Emails stop being
// retried when they expire, not after a number of tries.
func emailBackoff(attempts int) time.Duration {
	return min(5*time.Second<<min(max(attempts-1, 0), 10), 10*time.Minute)
}
