// Package soroban publishes Merkle roots to the proof-registry contract
// (contracts/proof-registry).
package soroban

import (
	"context"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"

	client "github.com/stellar/go/clients/rpcclient"
	"github.com/stellar/go/keypair"
	protocol "github.com/stellar/go/protocols/rpc"
	"github.com/stellar/go/strkey"
	"github.com/stellar/go/txnbuild"
	"github.com/stellar/go/xdr"

	"github.com/jes-labs/inlet/internal/usecase"
)

const (
	httpTimeout  = 20 * time.Second
	pollInterval = 2 * time.Second
	// A transaction not in a ledger by then never will be, so giving up is
	// safe: there is no late success to miss.
	txValidity = 60 * time.Second
	pollGrace  = 15 * time.Second

	// Offered on top of the resource fee, in stroops (0.001 XLM). Above the
	// minimum so a busy ledger does not price the transaction out.
	inclusionFee = 10_000
)

// Registry calls the contract's anchor function. It implements
// usecase.AnchorChainClient.
type Registry struct {
	rpc        *client.Client
	key        *keypair.Full
	contractID string
	contract   xdr.ScAddress
	passphrase string
}

func NewRegistry(rpcURL, passphrase, contractID, secretKey string) (*Registry, error) {
	key, err := keypair.ParseFull(secretKey)
	if err != nil {
		return nil, fmt.Errorf("anchor key is not a valid Stellar secret key") // never echo it
	}
	raw, err := strkey.Decode(strkey.VersionByteContract, contractID)
	if err != nil {
		return nil, fmt.Errorf("invalid contract id %q: %w", contractID, err)
	}
	var id xdr.ContractId
	copy(id[:], raw)
	return &Registry{
		rpc:        client.NewClient(rpcURL, &http.Client{Timeout: httpTimeout}),
		key:        key,
		contractID: contractID,
		contract:   xdr.ScAddress{Type: xdr.ScAddressTypeScAddressTypeContract, ContractId: &id},
		passphrase: passphrase,
	}, nil
}

// Address is the account that signs and pays.
func (r *Registry) Address() string { return r.key.Address() }

// AnchorRoot publishes a root and waits until the transaction is final.
func (r *Registry) AnchorRoot(ctx context.Context, rootHex string, txCount int) (usecase.AnchorReceipt, error) {
	root, err := hex.DecodeString(rootHex)
	if err != nil || len(root) != 32 {
		return usecase.AnchorReceipt{}, fmt.Errorf("root %q is not a 32-byte hex digest", rootHex)
	}
	rootArg, count := xdr.ScBytes(root), xdr.Uint32(txCount)
	op := &txnbuild.InvokeHostFunction{
		HostFunction: xdr.HostFunction{
			Type: xdr.HostFunctionTypeHostFunctionTypeInvokeContract,
			InvokeContract: &xdr.InvokeContractArgs{
				ContractAddress: r.contract,
				FunctionName:    "anchor",
				Args: []xdr.ScVal{
					{Type: xdr.ScValTypeScvBytes, Bytes: &rootArg},
					{Type: xdr.ScValTypeScvU32, U32: &count},
				},
			},
		},
	}

	account, err := r.rpc.LoadAccount(ctx, r.key.Address())
	if err != nil {
		return usecase.AnchorReceipt{}, fmt.Errorf("load anchor account: %w", err)
	}
	sequence, err := account.GetSequenceNumber()
	if err != nil {
		return usecase.AnchorReceipt{}, err
	}
	timeBounds := txnbuild.NewTimeout(int64(txValidity.Seconds()))
	build := func(fee int64) (*txnbuild.Transaction, error) {
		return txnbuild.NewTransaction(txnbuild.TransactionParams{
			SourceAccount:        &txnbuild.SimpleAccount{AccountID: r.key.Address(), Sequence: sequence},
			IncrementSequenceNum: true,
			Operations:           []txnbuild.Operation{op},
			BaseFee:              fee,
			Preconditions:        txnbuild.Preconditions{TimeBounds: timeBounds},
		})
	}

	draft, err := build(txnbuild.MinBaseFee)
	if err != nil {
		return usecase.AnchorReceipt{}, fmt.Errorf("build transaction: %w", err)
	}
	fee, err := r.prepare(ctx, draft, op)
	if err != nil {
		return usecase.AnchorReceipt{}, err
	}
	tx, err := build(fee)
	if err != nil {
		return usecase.AnchorReceipt{}, fmt.Errorf("build transaction: %w", err)
	}
	if tx, err = tx.Sign(r.passphrase, r.key); err != nil {
		return usecase.AnchorReceipt{}, fmt.Errorf("sign transaction: %w", err)
	}
	hash, err := r.submit(ctx, tx)
	if err != nil {
		return usecase.AnchorReceipt{}, err
	}
	return usecase.AnchorReceipt{TxHash: hash, ContractID: r.contractID}, nil
}

// prepare simulates the call, fills in the resources and authorization it
// needs, and returns the base fee to offer.
func (r *Registry) prepare(ctx context.Context, draft *txnbuild.Transaction, op *txnbuild.InvokeHostFunction) (int64, error) {
	envelope, err := draft.Base64()
	if err != nil {
		return 0, err
	}
	sim, err := r.rpc.SimulateTransaction(ctx, protocol.SimulateTransactionRequest{Transaction: envelope})
	if err != nil {
		return 0, fmt.Errorf("simulate: %w", err)
	}
	if sim.Error != "" {
		return 0, fmt.Errorf("contract rejected the call: %s", sim.Error)
	}
	var data xdr.SorobanTransactionData
	if err := xdr.SafeUnmarshalBase64(sim.TransactionDataXDR, &data); err != nil {
		return 0, fmt.Errorf("decode simulation: %w", err)
	}
	op.Ext = xdr.TransactionExt{V: 1, SorobanData: &data}
	for _, result := range sim.Results {
		if result.AuthXDR == nil {
			continue
		}
		for _, encoded := range *result.AuthXDR {
			var auth xdr.SorobanAuthorizationEntry
			if err := xdr.SafeUnmarshalBase64(encoded, &auth); err != nil {
				return 0, fmt.Errorf("decode authorization: %w", err)
			}
			op.Auth = append(op.Auth, auth)
		}
	}
	return inclusionFee, nil
}

func (r *Registry) submit(ctx context.Context, tx *txnbuild.Transaction) (string, error) {
	envelope, err := tx.Base64()
	if err != nil {
		return "", err
	}
	sent, err := r.rpc.SendTransaction(ctx, protocol.SendTransactionRequest{Transaction: envelope})
	if err != nil {
		return "", fmt.Errorf("send: %w", err)
	}
	if sent.Status != "PENDING" && sent.Status != "DUPLICATE" {
		return "", fmt.Errorf("network refused the transaction: %s %s", sent.Status, sent.ErrorResultXDR)
	}

	ctx, cancel := context.WithTimeout(ctx, txValidity+pollGrace)
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("transaction %s was not confirmed: %w", sent.Hash, ctx.Err())
		case <-time.After(pollInterval):
		}
		got, err := r.rpc.GetTransaction(ctx, protocol.GetTransactionRequest{Hash: sent.Hash})
		if err != nil {
			continue // a brief RPC outage does not mean the transaction failed
		}
		switch got.Status {
		case protocol.TransactionStatusSuccess:
			return sent.Hash, nil
		case protocol.TransactionStatusFailed:
			return "", fmt.Errorf("transaction %s failed: %s", sent.Hash, got.ResultXDR)
		}
	}
}
