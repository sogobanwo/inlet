package stellar

import (
	"fmt"
	"strconv"

	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/protocols/horizon"
	"github.com/stellar/go/protocols/horizon/operations"

	"github.com/jes-labs/inlet/internal/adapters"
)

const paymentsPageLimit = 200 // Horizon's maximum

// ledgerTransfers fetches every successful payment in a ledger. It returns all
// of them or an error, never a partial list.
//
// Covered: payment and both path payments. Horizon also lists create_account,
// account_merge and contract (Soroban token) transfers here; ParseOperations
// does not record those yet.
func (a *Adapter) ledgerTransfers(client *horizonclient.Client, ledger horizon.Ledger) ([]adapters.Transfer, error) {
	request := horizonclient.OperationRequest{
		ForLedger: uint(ledger.Sequence),
		Join:      "transactions", // memos live on the transaction
		Order:     horizonclient.OrderAsc,
		Limit:     paymentsPageLimit,
	}

	var transfers []adapters.Transfer
	for {
		page, err := client.Payments(request)
		if err != nil {
			return nil, fmt.Errorf("ledger %d payments: %w", ledger.Sequence, err)
		}
		records := page.Embedded.Records
		parsed, err := a.parsePayments(records, ledger)
		if err != nil {
			return nil, err
		}
		transfers = append(transfers, parsed...)
		if len(records) < paymentsPageLimit {
			return transfers, nil
		}
		request.Cursor = records[len(records)-1].PagingToken()
	}
}

// parsePayments converts payments of one ledger, each joined with its
// transaction, into transfers.
func (a *Adapter) parsePayments(records []operations.Operation, ledger horizon.Ledger) ([]adapters.Transfer, error) {
	var transfers []adapters.Transfer
	for _, op := range records {
		tx := op.GetBase().Transaction
		if tx == nil {
			return nil, fmt.Errorf("ledger %d: operation %s has no joined transaction", ledger.Sequence, op.GetID())
		}
		index, err := operationIndex(op)
		if err != nil {
			return nil, err
		}
		parsed, err := a.ParseOperations(*tx, []operations.Operation{op}, int64(ledger.Sequence), ledger.Hash)
		if err != nil {
			return nil, fmt.Errorf("ledger %d: %w", ledger.Sequence, err)
		}
		for i := range parsed {
			parsed[i].EventIndex = index
		}
		transfers = append(transfers, parsed...)
	}
	return transfers, nil
}

// operationIndex returns the operation's zero-based position in its
// transaction. The payments endpoint omits other operation types, so position
// in the response would not be stable; the ID's low 12 bits hold the real,
// one-based position (SEP-35).
func operationIndex(op operations.Operation) (int, error) {
	id, err := strconv.ParseInt(op.GetID(), 10, 64)
	if err != nil || id&0xfff == 0 {
		return 0, fmt.Errorf("unexpected operation id %q", op.GetID())
	}
	return int(id&0xfff) - 1, nil
}
