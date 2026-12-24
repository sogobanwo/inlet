package usecase

import (
	"context"
	"fmt"
	"log/slog"
)

type ConfirmationPoller struct {
	tips ChainTipReader
	txs  ConfirmationTxBeginner
	log  *slog.Logger
}

func NewConfirmationPoller(tips ChainTipReader, txs ConfirmationTxBeginner, log *slog.Logger) *ConfirmationPoller {
	return &ConfirmationPoller{tips: tips, txs: txs, log: log}
}

// PollChain runs one confirmation tick for chainID.
func (p *ConfirmationPoller) PollChain(ctx context.Context, chainID string, confirmationsRequired int) error {
	tip, err := p.tips.TipHeight(ctx, chainID)
	if err != nil {
		return fmt.Errorf("tip height for chain %s: %w", chainID, err)
	}

	tx, err := p.txs.BeginConfirmationTx(ctx)
	if err != nil {
		return fmt.Errorf("begin confirmation tx (chain %s): %w", chainID, err)
	}
	defer func() { _ = tx.Rollback() }()

	justConfirmed, err := tx.PollChain(ctx, chainID, tip, confirmationsRequired)
	if err != nil {
		return fmt.Errorf("poll chain %s: %w", chainID, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit confirmation tx (chain %s): %w", chainID, err)
	}

	p.log.Info("confirmation poll tick", "chain_id", chainID, "tip", tip, "just_confirmed", len(justConfirmed))
	return nil
}
