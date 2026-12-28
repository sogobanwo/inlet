package usecase

import (
	"context"
	"fmt"

	"github.com/jes-labs/inlet/internal/adapters"
	"github.com/jes-labs/inlet/internal/entity"
)

// TransferMapper converts an adapter Block into the entity.Transfers
// ProcessBlock needs (ING-5). Lookups run fresh per call, never cached, so a
// newly added monitored account (ING-8) is picked up without a restart.
// Any lookup failure fails the WHOLE block — silently dropping a transfer
// and committing the block would advance the cursor past a missed deposit.
type TransferMapper struct {
	accounts              MonitoredAccountResolver
	assets                AssetResolver
	chainID               string
	confirmationsRequired int
	finalityDepth         int
	assetDecimals         int
}

func NewTransferMapper(accounts MonitoredAccountResolver, assets AssetResolver, chainID string, confirmationsRequired, finalityDepth, assetDecimals int) *TransferMapper {
	return &TransferMapper{accounts, assets, chainID, confirmationsRequired, finalityDepth, assetDecimals}
}

func (m *TransferMapper) MapBlock(ctx context.Context, block adapters.Block) ([]entity.Transfer, int, error) {
	blockHeight, blockHash := block.Height, block.Hash
	var out []entity.Transfer
	skipped := 0

	for _, t := range block.Transfers {
		acctID, err := m.accounts.MonitoredAccountID(ctx, m.chainID, t.To)
		if err != nil {
			return nil, 0, fmt.Errorf("resolve monitored account %s: %w", t.To, err)
		}
		if acctID == nil {
			skipped++ // not one of ours — expected, not an error
			continue
		}
		if t.AmountRaw == nil {
			return nil, 0, fmt.Errorf("transfer %s#%d has no amount", t.TxHash, t.EventIndex)
		}
		assetID, err := m.assets.ResolveAsset(ctx, m.chainID, t.Asset.Symbol, t.Asset.ContractOrIssuer, m.assetDecimals)
		if err != nil {
			return nil, 0, fmt.Errorf("resolve asset %s: %w", t.Asset.Symbol, err)
		}

		tr := entity.Transfer{
			ChainID: m.chainID, MonitoredAccountID: *acctID, AssetID: assetID,
			TxHash: t.TxHash, EventIndex: t.EventIndex, OuterTxHash: t.OuterTxHash,
			From: t.From, To: t.To, MemoType: t.MemoType, Memo: t.Memo, MuxedID: t.MuxedID,
			AmountRaw: t.AmountRaw.String(), BlockHeight: &blockHeight, BlockHash: &blockHash,
		}
		// Finality-depth <= 1 adapters only emit final data: insert confirmed.
		if m.finalityDepth <= 1 {
			tr.Status, tr.Confirmations = "confirmed", m.confirmationsRequired
		} else {
			tr.Status = "pending"
		}
		out = append(out, tr)
	}
	return out, skipped, nil
}
