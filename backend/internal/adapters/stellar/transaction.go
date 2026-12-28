package stellar

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/stellar/go/clients/horizonclient"

	"github.com/jes-labs/inlet/internal/adapters"
)

// FindTransaction fetches one transaction's payments by hash, in the same form
// the live stream produces, plus the time its ledger closed. The hash may be
// the inner or the outer hash of a fee-bump.
//
// It returns adapters.ErrTransactionNotFound only when every provider says so:
// if one is unreachable, the transaction may still exist there.
func (a *Adapter) FindTransaction(ctx context.Context, hash string) (adapters.Block, time.Time, error) {
	var unavailable error
	for _, c := range a.clients {
		client := &horizonclient.Client{
			HorizonURL: c.HorizonURL,
			HTTP:       contextHTTP{HTTP: c.HTTP, ctx: ctx},
		}
		block, closedAt, err := a.findTransaction(client, hash)
		if err == nil {
			return block, closedAt, nil
		}
		if !errors.Is(err, adapters.ErrTransactionNotFound) {
			unavailable = err
		}
	}
	if unavailable != nil {
		return adapters.Block{}, time.Time{}, fmt.Errorf("find transaction %s: %w", hash, unavailable)
	}
	return adapters.Block{}, time.Time{}, adapters.ErrTransactionNotFound
}

func (a *Adapter) findTransaction(client *horizonclient.Client, hash string) (adapters.Block, time.Time, error) {
	// A transaction holds at most 100 operations, so one page has them all.
	page, err := client.Payments(horizonclient.OperationRequest{
		ForTransaction: hash,
		Join:           "transactions",
		Order:          horizonclient.OrderAsc,
		Limit:          paymentsPageLimit,
	})
	if horizonclient.IsNotFoundError(err) {
		return adapters.Block{}, time.Time{}, adapters.ErrTransactionNotFound
	}
	if err != nil {
		return adapters.Block{}, time.Time{}, err
	}
	records := page.Embedded.Records
	if len(records) == 0 {
		return adapters.Block{}, time.Time{}, adapters.ErrTransactionNotFound
	}
	// Unlike the per-ledger endpoint, this one also returns the payments of
	// failed transactions. Those moved no money.
	base := records[0].GetBase()
	if base.Transaction == nil {
		return adapters.Block{}, time.Time{}, fmt.Errorf("operation %s has no joined transaction", base.ID)
	}
	if !base.TransactionSuccessful || !base.Transaction.Successful {
		return adapters.Block{}, time.Time{}, adapters.ErrTransactionNotFound
	}

	ledger, err := client.LedgerDetail(uint32(base.Transaction.Ledger))
	if err != nil {
		return adapters.Block{}, time.Time{}, fmt.Errorf("ledger %d: %w", base.Transaction.Ledger, err)
	}
	transfers, err := a.parsePayments(records, ledger)
	if err != nil {
		return adapters.Block{}, time.Time{}, err
	}
	return adapters.Block{
		Height: int64(ledger.Sequence), Hash: ledger.Hash, Parent: ledger.PrevHash, Transfers: transfers,
	}, ledger.ClosedAt, nil
}
