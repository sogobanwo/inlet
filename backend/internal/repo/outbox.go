package repo

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo/sqlcgen"
	"github.com/jes-labs/inlet/internal/usecase"
)

// queueEmail stores an email in the caller's transaction: if what it is about
// is rolled back, it is never sent.
func queueEmail(ctx context.Context, q *sqlcgen.Queries, e usecase.Email) error {
	return q.QueueEmail(ctx, sqlcgen.QueueEmailParams{
		ToEmail: e.To, Subject: e.Subject, BodyText: e.Text, BodyHtml: e.HTML, ExpiresAt: time.Now().Add(e.TTL),
	})
}

func (p *Postgres) ClaimEmails(ctx context.Context) ([]usecase.QueuedEmail, error) {
	rows, err := p.queries.ClaimEmails(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]usecase.QueuedEmail, len(rows))
	for i, r := range rows {
		out[i] = usecase.QueuedEmail{ID: r.ID.String(), Attempts: int(r.Attempts), Email: usecase.Email{
			To: r.ToEmail, Subject: r.Subject, Text: r.BodyText, HTML: r.BodyHtml,
		}}
	}
	return out, nil
}

func (p *Postgres) finishEmail(ctx context.Context, id, status string, reason *string) error {
	uid, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	return p.queries.FinishEmail(ctx, sqlcgen.FinishEmailParams{ID: uid, Status: status, LastError: toNull(reason)})
}

func (p *Postgres) EmailSent(ctx context.Context, id string) error {
	return p.finishEmail(ctx, id, "sent", nil)
}

func (p *Postgres) EmailFailed(ctx context.Context, id, reason string) error {
	return p.finishEmail(ctx, id, "failed", &reason)
}

func (p *Postgres) RetryEmail(ctx context.Context, id, reason string, at time.Time) error {
	uid, err := uuid.Parse(id)
	if err != nil {
		return err
	}
	return p.queries.RetryEmail(ctx, sqlcgen.RetryEmailParams{ID: uid, LastError: toNull(&reason), NextAttemptAt: at})
}

func (p *Postgres) TidyEmails(ctx context.Context) (int64, error) {
	expired, err := p.queries.ExpireEmails(ctx)
	if err != nil {
		return 0, err
	}
	return expired, p.queries.DeleteOldEmails(ctx)
}

func (p *Postgres) ServiceStatus(ctx context.Context) (entity.ServiceStatus, error) {
	r, err := p.queries.ServiceStatus(ctx)
	return entity.ServiceStatus{Deposits: r.Deposits, Proofs: r.Proofs, Emails: r.Emails}, err
}

// Announce queues an email to every owner, or only counts them.
func (p *Postgres) Announce(ctx context.Context, send bool, mail func(to string) usecase.Email) (int, error) {
	n := 0
	err := p.inTx(ctx, func(q *sqlcgen.Queries) error {
		owners, err := q.AllOwnerEmails(ctx)
		n = len(owners)
		if err != nil || !send {
			return err
		}
		for _, to := range owners {
			if err := queueEmail(ctx, q, mail(to)); err != nil {
				return err
			}
		}
		return nil
	})
	return n, err
}
