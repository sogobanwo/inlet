package repo

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/repo/sqlcgen"
	"github.com/jes-labs/inlet/internal/usecase"
)

func (p *Postgres) StartAdminCode(ctx context.Context, adminUserID string, code usecase.NewCode, mail usecase.Email) error {
	id, err := uuid.Parse(adminUserID)
	if err != nil {
		return fmt.Errorf("invalid admin id %q: %w", adminUserID, err)
	}
	return p.inTx(ctx, func(q *sqlcgen.Queries) error {
		if err := q.DeleteExpiredAdminCodes(ctx); err != nil {
			return err
		}
		if err := q.LockBusinessCodes(ctx, adminUserID); err != nil {
			return err
		}
		n, err := q.CountAdminCodesSent(ctx, id)
		if err != nil {
			return err
		}
		if n >= usecase.MaxCodesPerHour {
			return usecase.ErrTooManyCodes
		}
		if err := q.InsertAdminCode(ctx, sqlcgen.InsertAdminCodeParams{TokenHash: code.TokenHash, AdminUserID: id, CodeHash: code.CodeHash, ExpiresAt: code.ExpiresAt}); err != nil {
			return err
		}
		return queueEmail(ctx, q, mail)
	})
}

func (p *Postgres) ConfirmAdminCode(ctx context.Context, tokenHash, codeHash string) (string, error) {
	var id string
	err := p.inTx(ctx, func(q *sqlcgen.Queries) error {
		c, err := q.AdminCodeForUpdate(ctx, tokenHash)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && c.Attempts >= usecase.MaxCodeAttempts) {
			return usecase.ErrCodeEnded
		}
		if err != nil {
			return err
		}
		if subtle.ConstantTimeCompare([]byte(c.CodeHash), []byte(codeHash)) != 1 {
			return q.CountAdminCodeAttempt(ctx, tokenHash) // without an error, so that the count is kept
		}
		id = c.AdminUserID.String()
		return q.DeleteAdminCode(ctx, tokenHash)
	})
	if err == nil && id == "" {
		return "", usecase.ErrWrongCode
	}
	return id, err
}
