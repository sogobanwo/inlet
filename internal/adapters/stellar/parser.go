package stellar

import (
	"encoding/base64"
	"fmt"
	"math/big"
	"strings"

	"github.com/jes-labs/inlet/internal/adapters"
	"github.com/stellar/go/protocols/horizon"
	"github.com/stellar/go/protocols/horizon/operations"
)

// ParseOperations converts payment / path-payment operations from a single
// transaction into adapters.Transfer rows, one per operation (EventIndex = op
// index in `ops`, matching FR-ING-1). ops is assumed to be in the
// transaction-relative order Horizon returns them in.
func (a *Adapter) ParseOperations(tx horizon.Transaction, ops []operations.Operation, blockHeight int64, blockHash string) ([]adapters.Transfer, error) {
	var transfers []adapters.Transfer
	var outerHash *string
	txHash := tx.Hash

	// Fee-bump detection (FR-ING-7): both FeeBumpTransaction and
	// InnerTransaction are pointers, nil on ordinary transactions — guard
	// before dereferencing. Read the hash off each nested struct directly
	// rather than off the ambiguous top-level tx.Hash.
	if tx.FeeBumpTransaction != nil && tx.InnerTransaction != nil {
		outer := tx.FeeBumpTransaction.Hash
		outerHash = &outer
		txHash = tx.InnerTransaction.Hash
	}

	// Memo is transaction-level (ING-3 / FR-RTE-3/4): canonicalize once and
	// attach the same value to every transfer row produced by this tx.
	memoType, memo, err := a.canonicalTransactionMemo(tx)
	if err != nil {
		return nil, fmt.Errorf("tx %s: %w", txHash, err)
	}

	for i, op := range ops {
		var amountStr, from, to string
		var assetType, assetCode, assetIssuer string

		switch v := op.(type) {
		case operations.Payment:
			amountStr, from, to = v.Amount, v.From, v.To
			assetType, assetCode, assetIssuer = v.Asset.Type, v.Asset.Code, v.Asset.Issuer
		case operations.PathPayment: // json type "path_payment_strict_receive"
			amountStr, from, to = v.Amount, v.From, v.To
			assetType, assetCode, assetIssuer = v.Asset.Type, v.Asset.Code, v.Asset.Issuer
		case operations.PathPaymentStrictSend:
			amountStr, from, to = v.Amount, v.From, v.To
			assetType, assetCode, assetIssuer = v.Asset.Type, v.Asset.Code, v.Asset.Issuer
		default:
			continue // not a value-movement op
		}

		amountRaw, err := amountToStroops(amountStr)
		if err != nil {
			return nil, fmt.Errorf("tx %s op %d: %w", txHash, i, err)
		}

		asset := adapters.AssetRef{Symbol: "XLM"}
		if assetType != "native" {
			asset.Symbol = assetCode
			issuer := assetIssuer
			asset.ContractOrIssuer = &issuer
		}

		transfers = append(transfers, adapters.Transfer{
			TxHash:      txHash,
			OuterTxHash: outerHash,
			EventIndex:  i,
			From:        a.NormalizeAddress(from),
			To:          a.NormalizeAddress(to),
			Asset:       asset,
			AmountRaw:   amountRaw,
			MemoType:    memoType,
			Memo:        memo,
			BlockHeight: blockHeight,
			BlockHash:   blockHash,
		})
	}

	return transfers, nil
}

// canonicalTransactionMemo extracts and canonicalizes the transaction-level
// memo via CanonicalizeMemo (FR-RTE-4). Returns (nil, nil, nil) when the
// transaction has no memo (MemoType "" or "none").
func (a *Adapter) canonicalTransactionMemo(tx horizon.Transaction) (*string, *string, error) {
	if tx.MemoType == "" || tx.MemoType == "none" {
		return nil, nil, nil
	}

	rawMemo := tx.Memo
	// For text memos, prefer MemoBytes (base64, populated by Horizon only
	// for memo_type "text") over the plain `memo` string. Horizon's JSON
	// marshaling can lossily replace invalid UTF-8 sequences in `memo`
	// itself; `memo_bytes` is the byte-exact source, which matters here
	// since FR-RTE-4 requires matching to be a byte compare.
	if tx.MemoType == "text" && tx.MemoBytes != "" {
		decoded, err := base64.StdEncoding.DecodeString(tx.MemoBytes)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid memo_bytes: %w", err)
		}
		rawMemo = string(decoded)
	}

	canonType, canonMemo, err := a.CanonicalizeMemo(tx.MemoType, rawMemo)
	if err != nil {
		return nil, nil, err
	}
	return &canonType, &canonMemo, nil
}

// amountToStroops converts a Horizon decimal amount string (up to 7 fractional
// digits) into stroops as an exact integer, with no floating-point path.
func amountToStroops(amountStr string) (*big.Int, error) {
	if amountStr == "" {
		return nil, fmt.Errorf("empty amount")
	}

	parts := strings.SplitN(amountStr, ".", 2)
	whole := parts[0]
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
	}
	if whole == "" {
		return nil, fmt.Errorf("invalid amount %q: missing whole part", amountStr)
	}
	if len(frac) > 7 {
		return nil, fmt.Errorf("unexpected precision in amount %q", amountStr)
	}
	frac += strings.Repeat("0", 7-len(frac))

	raw, ok := new(big.Int).SetString(whole+frac, 10)
	if !ok {
		return nil, fmt.Errorf("invalid amount %q", amountStr)
	}
	return raw, nil
}
