package repo

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo/sqlcgen"
	"github.com/jes-labs/inlet/internal/usecase"
)

func fromNullUUID(id uuid.NullUUID) *string {
	if !id.Valid {
		return nil
	}
	s := id.UUID.String()
	return &s
}

// EnsureVerifiedAsset trusts a well-known asset unless staff already decided on it.
func (p *Postgres) EnsureVerifiedAsset(ctx context.Context, chainID, symbol, issuer string, decimals int) error {
	cid, err := uuid.Parse(chainID)
	if err != nil {
		return fmt.Errorf("invalid chain id %q: %w", chainID, err)
	}
	return p.queries.EnsureVerifiedAsset(ctx, sqlcgen.EnsureVerifiedAssetParams{
		ChainID: cid, Symbol: symbol, ContractOrIssuer: toNull(&issuer), Decimals: int32(decimals),
	})
}

func (p *Postgres) StaffAssets(ctx context.Context) ([]entity.StaffAsset, error) {
	rows, err := p.queries.StaffListAssets(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]entity.StaffAsset, len(rows))
	for i, r := range rows {
		out[i] = entity.StaffAsset{
			ID: r.ID.String(), Chain: r.Chain, Symbol: r.Symbol, Issuer: fromNull(r.ContractOrIssuer),
			Decimals: int(r.Decimals), Verified: r.Active, TransferCount: r.TransferCount, CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

func (p *Postgres) StaffTransfers(ctx context.Context, status, search *string, limit, offset int) ([]entity.StaffTransfer, error) {
	rows, err := p.queries.StaffListTransfers(ctx, sqlcgen.StaffListTransfersParams{
		Status: toNull(status), Search: toNull(search), LimitCount: int32(limit), OffsetCount: int32(offset),
	})
	if err != nil {
		return nil, err
	}
	out := make([]entity.StaffTransfer, len(rows))
	for i, r := range rows {
		out[i] = entity.StaffTransfer{
			ID: r.ID.String(), Chain: r.Chain, AssetSymbol: r.AssetSymbol, AssetDecimals: int(r.AssetDecimals),
			AssetIssuer: fromNull(r.AssetIssuer), AssetVerified: r.AssetVerified, TxHash: r.TxHash,
			From: r.FromAddress, To: r.ToAddress, MemoType: fromNull(r.MemoType), Memo: fromNull(r.Memo),
			AmountRaw: r.AmountRaw, Status: r.Status, BlockHeight: fromNullI64(r.BlockHeight), CreatedAt: r.CreatedAt,
			Routed: r.DepositRouteID.Valid, CustomerID: fromNullUUID(r.CustomerID),
			CustomerEmail: fromNull(r.CustomerEmail), WalletLabel: fromNull(r.WalletLabel),
		}
	}
	return out, nil
}

func (p *Postgres) StaffRoutesForTransfer(ctx context.Context, transferID, search string) ([]entity.StaffRoute, error) {
	id, err := uuid.Parse(transferID)
	if err != nil {
		return []entity.StaffRoute{}, nil
	}
	rows, err := p.queries.StaffRoutesForTransfer(ctx, sqlcgen.StaffRoutesForTransferParams{TransferID: id, Search: search})
	if err != nil {
		return nil, err
	}
	out := make([]entity.StaffRoute, len(rows))
	for i, r := range rows {
		out[i] = entity.StaffRoute{
			ID: r.ID.String(), Memo: fromNull(r.Memo), Active: r.Active, WalletID: r.WalletID.String(),
			WalletLabel: fromNull(r.WalletLabel), CustomerEmail: r.CustomerEmail,
		}
	}
	return out, nil
}

func (p *Postgres) StaffAudit(ctx context.Context, limit, offset int) ([]entity.StaffAuditEntry, error) {
	rows, err := p.queries.StaffListAudit(ctx, sqlcgen.StaffListAuditParams{Limit: int32(limit), Offset: int32(offset)})
	if err != nil {
		return nil, err
	}
	out := make([]entity.StaffAuditEntry, len(rows))
	for i, r := range rows {
		out[i] = entity.StaffAuditEntry{
			ID: r.ID.String(), Action: r.Action, EntityType: fromNull(r.EntityType), EntityID: fromNullUUID(r.EntityID),
			Detail: r.Detail, AdminEmail: r.AdminEmail, CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

// StaffMembers leaves out the system actor: nobody can sign in as it.
func (p *Postgres) StaffMembers(ctx context.Context) ([]entity.StaffMember, error) {
	rows, err := p.queries.StaffListMembers(ctx, systemActorEmail)
	if err != nil {
		return nil, err
	}
	out := make([]entity.StaffMember, len(rows))
	for i, r := range rows {
		out[i] = entity.StaffMember{
			ID: r.ID.String(), Email: r.Email, DisplayName: fromNull(r.DisplayName), Role: r.Role,
			Active: r.Active, CreatedAt: r.CreatedAt,
		}
		if r.LastLoginAt.Valid {
			out[i].LastLoginAt = &rows[i].LastLoginAt.Time
		}
	}
	return out, nil
}

func (p *Postgres) StaffMember(ctx context.Context, id string) (entity.StaffMember, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return entity.StaffMember{}, fmt.Errorf("invalid admin id %q: %w", id, err)
	}
	r, err := p.queries.StaffMember(ctx, uid)
	if err != nil {
		return entity.StaffMember{}, err
	}
	return entity.StaffMember{ID: r.ID.String(), Email: r.Email, DisplayName: fromNull(r.DisplayName), Role: r.Role, Active: true}, nil
}

func (p *Postgres) StaffAddresses(ctx context.Context) ([]entity.StaffAddress, error) {
	rows, err := p.queries.StaffListAddresses(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]entity.StaffAddress, len(rows))
	for i, r := range rows {
		out[i] = entity.StaffAddress{
			ID: r.ID.String(), ChainID: r.ChainID.String(), Chain: r.Chain, Address: r.Address,
			Active: r.Active, RouteCount: r.RouteCount, CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

func (p *Postgres) EndAdminSession(ctx context.Context, tokenHash string) error {
	return p.queries.DeleteAdminSession(ctx, tokenHash)
}

// SetAssetApproval decides whether a token counts as money. Approving it also
// sends the confirmations that were held back while it was unverified.
func (b *postgresAdminMutationTx) SetAssetApproval(ctx context.Context, meta usecase.AdminMutationMeta, assetID string, approved bool) error {
	id, err := uuid.Parse(assetID)
	if err != nil {
		return usecase.ErrNotFound
	}
	before, err := b.q.AssetForUpdate(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return usecase.ErrNotFound
	}
	if err != nil {
		return err
	}
	if before.Active == approved {
		return nil
	}
	if err := b.q.SetAssetActive(ctx, sqlcgen.SetAssetActiveParams{ID: id, Active: approved}); err != nil {
		return err
	}

	action := "asset.withdraw_approval"
	if approved {
		action = "asset.approve"
		held, err := b.q.UnannouncedTransfersForAsset(ctx, id)
		if err != nil {
			return err
		}
		for _, t := range held {
			if err := enqueueTransferWebhook(ctx, b.q, "tx.confirmed", t.ID, t.DepositRouteID); err != nil {
				return fmt.Errorf("enqueue webhook for transfer %s: %w", t.ID, err)
			}
		}
	}
	detail, err := json.Marshal(map[string]any{"symbol": before.Symbol, "issuer": fromNull(before.ContractOrIssuer)})
	if err != nil {
		return err
	}
	return b.writeAudit(ctx, meta, action, "assets", assetID, detail)
}

func (p *Postgres) StaffAPIKeys(ctx context.Context, customerID string) ([]entity.StaffAPIKey, error) {
	id, err := uuid.Parse(customerID)
	if err != nil {
		return []entity.StaffAPIKey{}, nil
	}
	rows, err := p.queries.StaffListAPIKeys(ctx, id)
	if err != nil {
		return nil, err
	}
	out := make([]entity.StaffAPIKey, len(rows))
	for i, r := range rows {
		out[i] = entity.StaffAPIKey{ID: r.ID.String(), Environment: r.Environment, Active: r.Active, CreatedAt: r.CreatedAt}
	}
	return out, nil
}

func (b *postgresAdminMutationTx) CreateCustomer(ctx context.Context, meta usecase.AdminMutationMeta, email, orgName string) (string, error) {
	var org *string
	if orgName != "" {
		org = &orgName
	}
	id, err := b.q.CreateCustomer(ctx, sqlcgen.CreateCustomerParams{Email: email, OrgName: toNull(org)})
	if isUniqueViolation(err) {
		return "", usecase.ErrDuplicateEmail
	}
	if err != nil {
		return "", err
	}
	detail, err := json.Marshal(map[string]any{"email": email, "org_name": org})
	if err != nil {
		return "", err
	}
	return id.String(), b.writeAudit(ctx, meta, "customer.create", "users", id.String(), detail)
}
