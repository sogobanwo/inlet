package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo/sqlcgen"
	"github.com/jes-labs/inlet/internal/usecase"
)

const auditActionKYCUpdate = "user.kyc_update"

func (p *Postgres) ListCustomers(ctx context.Context, f usecase.CustomerFilter) ([]entity.Customer, error) {
	if f.Limit < 1 || f.Limit > math.MaxInt32 || f.Offset < 0 || f.Offset > math.MaxInt32 {
		return nil, fmt.Errorf("list customers: invalid paging limit=%d offset=%d", f.Limit, f.Offset)
	}
	arg := sqlcgen.ListCustomersParams{
		LimitCount:  int32(f.Limit),
		OffsetCount: int32(f.Offset),
	}
	if f.KYCStatus != nil {
		if !f.KYCStatus.Valid() {
			return nil, usecase.ErrInvalidKYCStatus
		}
		arg.KycStatus = sql.NullString{String: string(*f.KYCStatus), Valid: true}
	}

	rows, err := p.queries.ListCustomers(ctx, arg)
	if err != nil {
		return nil, err
	}
	items := make([]entity.Customer, len(rows))
	for i, r := range rows {
		items[i] = entity.Customer{
			ID: r.ID.String(), Email: r.Email, OrgName: fromNull(r.OrgName),
			KYCStatus: r.KycStatus, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}
	}
	return items, nil
}

func (p *Postgres) GetCustomer(ctx context.Context, customerID string) (*entity.CustomerDetail, error) {
	id, err := uuid.Parse(customerID)
	if err != nil {
		return nil, usecase.ErrCustomerNotFound
	}
	row, err := p.queries.GetCustomer(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, usecase.ErrCustomerNotFound
	}
	if err != nil {
		return nil, err
	}
	return &entity.CustomerDetail{
		Customer: entity.Customer{
			ID: row.ID.String(), Email: row.Email, OrgName: fromNull(row.OrgName),
			KYCStatus: row.KycStatus, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		},
		WalletCount: row.WalletCount,
	}, nil
}

// SetCustomerKYCStatus moves users.kyc_status and writes the audit row in the
// caller's transaction (FR-TEN-3). The vocabulary is checked here before any
// SQL runs; the users_kyc_status_check constraint remains the last line of
// defence. A no-op change is rejected and never audited.
func (b *postgresAdminMutationTx) SetCustomerKYCStatus(ctx context.Context, meta usecase.AdminMutationMeta, customerID string, status usecase.KYCStatus, note string) error {
	if !status.Valid() {
		return usecase.ErrInvalidKYCStatus
	}
	id, err := uuid.Parse(customerID)
	if err != nil {
		return usecase.ErrCustomerNotFound
	}

	before, err := b.q.GetCustomerKYCForUpdate(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return usecase.ErrCustomerNotFound
	}
	if err != nil {
		return err
	}
	if before == string(status) {
		return usecase.ErrKYCStatusUnchanged
	}

	if err := b.q.SetCustomerKYCStatus(ctx, sqlcgen.SetCustomerKYCStatusParams{
		ID: id, KycStatus: string(status),
	}); err != nil {
		return err
	}

	detail := map[string]any{
		"before": map[string]any{"kyc_status": before},
		"after":  map[string]any{"kyc_status": string(status)},
	}
	if note != "" {
		detail["note"] = note
	}
	raw, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	return b.writeAudit(ctx, meta, auditActionKYCUpdate, "users", id.String(), raw)
}
