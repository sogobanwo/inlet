package evm

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/jes-labs/inlet/internal/adapters"
)

// ParseLog converts one ERC-20 Transfer log into an adapters.Transfer.
// Returns nil, nil if the log is not an ERC-20 Transfer event.
func (a *Adapter) ParseLog(log RPCLog, blockHeight int64, blockHash string) (*adapters.Transfer, error) {
	if len(log.Topics) < 3 {
		return nil, nil // Not a Transfer(address,address,uint256) event
	}

	if !strings.EqualFold(log.Topics[0], erc20TransferTopic) {
		return nil, nil // Different event signature
	}

	from, err := parseTopicAddress(log.Topics[1])
	if err != nil {
		return nil, fmt.Errorf("parse from address from topic: %w", err)
	}

	to, err := parseTopicAddress(log.Topics[2])
	if err != nil {
		return nil, fmt.Errorf("parse to address from topic: %w", err)
	}

	amount, err := parseUint256(log.Data)
	if err != nil {
		return nil, fmt.Errorf("parse transfer amount: %w", err)
	}

	eventIndex, err := parseHexInt(log.LogIndex)
	if err != nil {
		return nil, fmt.Errorf("parse log index %q: %w", log.LogIndex, err)
	}

	contractAddr := a.NormalizeAddress(log.Address)
	symbol := a.resolveTokenSymbol(contractAddr)

	return &adapters.Transfer{
		TxHash:      strings.ToLower(log.TransactionHash),
		EventIndex:  eventIndex,
		From:        from,
		To:          to,
		Asset: adapters.AssetRef{
			Symbol:           symbol,
			ContractOrIssuer: &contractAddr,
		},
		AmountRaw:   amount,
		BlockHeight: blockHeight,
		BlockHash:   strings.ToLower(blockHash),
	}, nil
}

// ParseNativeTransfer parses an external native transaction (ETH/POL) if value > 0.
// Returns nil if the transaction does not represent a native value transfer.
func (a *Adapter) ParseNativeTransfer(tx RPCTransaction, blockHeight int64, blockHash string) (*adapters.Transfer, error) {
	if tx.To == nil || *tx.To == "" {
		return nil, nil // Contract creation
	}

	cleanVal := strings.TrimPrefix(tx.Value, "0x")
	if cleanVal == "" || cleanVal == "0" {
		return nil, nil // No value transferred
	}

	amount, ok := new(big.Int).SetString(cleanVal, 16)
	if !ok {
		return nil, fmt.Errorf("invalid tx value hex %q", tx.Value)
	}
	if amount.Sign() <= 0 {
		return nil, nil
	}

	from := a.NormalizeAddress(tx.From)
	to := a.NormalizeAddress(*tx.To)

	return &adapters.Transfer{
		TxHash:      strings.ToLower(tx.Hash),
		EventIndex:  0, // External native transfer is primary event 0 of the tx
		From:        from,
		To:          to,
		Asset: adapters.AssetRef{
			Symbol:           a.cfg.NativeSymbol,
			ContractOrIssuer: nil, // native asset
		},
		AmountRaw:   amount,
		BlockHeight: blockHeight,
		BlockHash:   strings.ToLower(blockHash),
	}, nil
}

// ParseBlock converts an RPCBlock and its associated ERC-20 logs into an adapters.Block.
func (a *Adapter) ParseBlock(block *RPCBlock, logs []RPCLog) (*adapters.Block, error) {
	height, err := parseHexInt64(block.Number)
	if err != nil {
		return nil, fmt.Errorf("parse block number %q: %w", block.Number, err)
	}
	blockHash := strings.ToLower(block.Hash)
	parentHash := strings.ToLower(block.ParentHash)

	var transfers []adapters.Transfer

	// 1. Parse external native ETH transfers from block transactions (EVM-3)
	for _, tx := range block.Transactions {
		t, err := a.ParseNativeTransfer(tx, height, blockHash)
		if err != nil {
			return nil, fmt.Errorf("parse tx %s: %w", tx.Hash, err)
		}
		if t != nil {
			transfers = append(transfers, *t)
		}
	}

	// 2. Parse ERC-20 Transfer logs (EVM-1)
	for _, log := range logs {
		if log.Removed {
			continue // Skip removed logs in reorg situations
		}
		t, err := a.ParseLog(log, height, blockHash)
		if err != nil {
			return nil, fmt.Errorf("parse log in tx %s: %w", log.TransactionHash, err)
		}
		if t != nil {
			transfers = append(transfers, *t)
		}
	}

	return &adapters.Block{
		Height:    height,
		Hash:      blockHash,
		Parent:    parentHash,
		Transfers: transfers,
	}, nil
}

func (a *Adapter) resolveTokenSymbol(contract string) string {
	if val, ok := a.symbolCache.Load(contract); ok {
		return val.(string)
	}
	// Default placeholder if unknown; asset resolution in database will record and flag
	return "ERC20"
}

func parseTopicAddress(topic string) (string, error) {
	clean := strings.TrimPrefix(topic, "0x")
	if len(clean) < 40 {
		return "", fmt.Errorf("invalid topic address length (%d): %s", len(clean), topic)
	}
	addr := "0x" + clean[len(clean)-40:]
	return strings.ToLower(addr), nil
}

func parseUint256(data string) (*big.Int, error) {
	clean := strings.TrimPrefix(data, "0x")
	if clean == "" {
		return big.NewInt(0), nil
	}
	val, ok := new(big.Int).SetString(clean, 16)
	if !ok {
		return nil, fmt.Errorf("invalid uint256 hex: %s", data)
	}
	return val, nil
}
