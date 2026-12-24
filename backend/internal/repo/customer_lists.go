package repo

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo/sqlcgen"
)

// The customer list endpoints. Every query is scoped by user and environment.

func (p *Postgres) ListWallets(ctx context.Context, userID, environment string) ([]entity.CustomerWallet, error) {
	uid, err := parseUserID(userID)
	if err != nil {
		return nil, err
	}
	wallets, err := p.queries.ListWalletsForCustomer(ctx, sqlcgen.ListWalletsForCustomerParams{UserID: uid, Environment: environment})
	if err != nil {
		return nil, err
	}
	routes, err := p.queries.ListDepositRoutesForCustomer(ctx, sqlcgen.ListDepositRoutesForCustomerParams{UserID: uid, Environment: environment})
	if err != nil {
		return nil, err
	}
	byWallet := make(map[uuid.UUID][]entity.CustomerRoute)
	for _, r := range routes {
		byWallet[r.WalletID] = append(byWallet[r.WalletID], entity.CustomerRoute{
			ID: r.ID.String(), Chain: r.Chain, Address: r.Address,
			MemoType: stringPtr(r.MemoType), Memo: stringPtr(r.Memo), Active: r.Active, CreatedAt: r.CreatedAt,
		})
	}
	out := make([]entity.CustomerWallet, len(wallets))
	for i, w := range wallets {
		out[i] = entity.CustomerWallet{ID: w.ID.String(), Label: stringPtr(w.Label), CreatedAt: w.CreatedAt, DepositRoutes: byWallet[w.ID]}
		if out[i].DepositRoutes == nil {
			out[i].DepositRoutes = []entity.CustomerRoute{}
		}
	}
	return out, nil
}

func (p *Postgres) ListWebhookEndpoints(ctx context.Context, userID, environment string) ([]entity.CustomerWebhookEndpoint, error) {
	uid, err := parseUserID(userID)
	if err != nil {
		return nil, err
	}
	rows, err := p.queries.ListWebhookEndpointsForCustomer(ctx, sqlcgen.ListWebhookEndpointsForCustomerParams{UserID: uid, Environment: environment})
	if err != nil {
		return nil, err
	}
	out := make([]entity.CustomerWebhookEndpoint, len(rows))
	for i, r := range rows {
		out[i] = entity.CustomerWebhookEndpoint{ID: r.ID.String(), URL: r.Url, Active: r.Active, CreatedAt: r.CreatedAt}
	}
	return out, nil
}

func (p *Postgres) ListWebhookEvents(ctx context.Context, userID, environment string) ([]entity.CustomerWebhookEvent, error) {
	uid, err := parseUserID(userID)
	if err != nil {
		return nil, err
	}
	rows, err := p.queries.ListWebhookEventsForCustomer(ctx, sqlcgen.ListWebhookEventsForCustomerParams{UserID: uid, Environment: environment})
	if err != nil {
		return nil, err
	}
	out := make([]entity.CustomerWebhookEvent, len(rows))
	for i, r := range rows {
		out[i] = entity.CustomerWebhookEvent{
			ID: r.ID.String(), EventType: r.EventType, EndpointURL: r.Url,
			TransferID: uuidPtr(r.TransactionID), BatchID: uuidPtr(r.MerkleBatchID),
			Status: r.DeliveryStatus, RetryCount: int(r.RetryCount), NextRetryAt: timePtr(r.NextRetryAt),
			FailureReason: stringPtr(r.FailureReason), CreatedAt: r.CreatedAt,
		}
	}
	return out, nil
}

func (p *Postgres) ListProofBatches(ctx context.Context, userID, environment string) ([]entity.CustomerProofBatch, error) {
	uid, err := parseUserID(userID)
	if err != nil {
		return nil, err
	}
	rows, err := p.queries.ListProofBatchesForCustomer(ctx, sqlcgen.ListProofBatchesForCustomerParams{UserID: uid, Environment: environment})
	if err != nil {
		return nil, err
	}
	out := make([]entity.CustomerProofBatch, len(rows))
	for i, r := range rows {
		ids := make([]string, len(r.TransferIds))
		for j, id := range r.TransferIds {
			ids[j] = id.String()
		}
		out[i] = entity.CustomerProofBatch{
			ID: r.ID.String(), MerkleRoot: r.MerkleRoot.String, Status: r.Status, TxCount: int(r.TxCount),
			TransferIDs: ids, AnchorTxHash: stringPtr(r.AnchorTxHash), AnchorContract: stringPtr(r.AnchorContract),
			ClosedAt: timePtr(r.ClosedAt), AnchoredAt: timePtr(r.AnchoredAt),
		}
	}
	return out, nil
}

func parseUserID(id string) (uuid.UUID, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("invalid user_id %q: %w", id, err)
	}
	return uid, nil
}

func stringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	return &v.String
}

func timePtr(v sql.NullTime) *time.Time {
	if !v.Valid {
		return nil
	}
	return &v.Time
}

func uuidPtr(v uuid.NullUUID) *string {
	if !v.Valid {
		return nil
	}
	s := v.UUID.String()
	return &s
}
