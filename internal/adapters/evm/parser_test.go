package evm

import (
	"math/big"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeAddress(t *testing.T) {
	adapter := New(Config{})

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "Checksummed address EIP-55",
			input:    "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed",
			expected: "0x5aaeb6053f3e94c9b9a09f33669435e7ef1beaed",
		},
		{
			name:     "All uppercase address",
			input:    "0XFB6916095CA1DF60BB79CE92CE3EA74C37C5D359",
			expected: "0xfb6916095ca1df60bb79ce92ce3ea74c37c5d359",
		},
		{
			name:     "Already lowercase",
			input:    "0xdbf03b407c01e7cd3cbea99509d93f8dddc8c6fb",
			expected: "0xdbf03b407c01e7cd3cbea99509d93f8dddc8c6fb",
		},
		{
			name:     "Surrounding whitespace trimmed",
			input:    "  0xAbCdEf1234567890aBcDeF1234567890AbCdEf12  ",
			expected: "0xabcdef1234567890abcdef1234567890abcdef12",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := adapter.NormalizeAddress(tt.input)
			assert.Equal(t, tt.expected, got)
		})
	}
}

func TestCanonicalizeMemo_Rejected(t *testing.T) {
	adapter := New(Config{})

	_, _, err := adapter.CanonicalizeMemo("text", "hello")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "memos")

	_, _, err = adapter.CanonicalizeMemo("id", "12345")
	require.Error(t, err)

	// Empty is acceptable no-op
	mType, memo, err := adapter.CanonicalizeMemo("", "")
	require.NoError(t, err)
	assert.Empty(t, mType)
	assert.Empty(t, memo)
}

func TestParseLog_ERC20Transfer_Uint256Max(t *testing.T) {
	adapter := New(Config{
		KnownTokens: map[string]string{
			"0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48": "USDC",
		},
	})

	// uint256 max = 2^256 - 1
	uint256MaxHex := "0xffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	expectedMax, ok := new(big.Int).SetString("115792089237316195423570985008687907853269984665640564039457584007913129639935", 10)
	require.True(t, ok)

	checksumFrom := "0x5aAeb6053F3E94C9b9A09f33669435E7Ef1BeAed"
	checksumTo := "0xfB6916095ca1df60bB79Ce92cE3Ea74c37c5d359"

	log := RPCLog{
		Address: "0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48", // USDC mixed case
		Topics: []string{
			erc20TransferTopic,
			"0x000000000000000000000000" + strings.TrimPrefix(checksumFrom, "0x"),
			"0x000000000000000000000000" + strings.TrimPrefix(checksumTo, "0x"),
		},
		Data:             uint256MaxHex,
		BlockNumber:      "0x10",
		TransactionHash:  "0x88df016429689c079f3b2f6ad39fa052532c56795b733da78a91ebe6a713944b",
		TransactionIndex: "0x1",
		BlockHash:        "0x1f94f926ff6419a416b2512a873138b58a183d2cbe27ef3e8b79e2a4a7065961",
		LogIndex:         "0x5",
	}

	transfer, err := adapter.ParseLog(log, 16, log.BlockHash)
	require.NoError(t, err)
	require.NotNil(t, transfer)

	assert.Equal(t, strings.ToLower(log.TransactionHash), transfer.TxHash)
	assert.Equal(t, 5, transfer.EventIndex)
	assert.Equal(t, strings.ToLower(checksumFrom), transfer.From)
	assert.Equal(t, strings.ToLower(checksumTo), transfer.To)
	assert.Equal(t, "USDC", transfer.Asset.Symbol)
	require.NotNil(t, transfer.Asset.ContractOrIssuer)
	assert.Equal(t, "0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48", *transfer.Asset.ContractOrIssuer)
	assert.Equal(t, expectedMax, transfer.AmountRaw)
	assert.Equal(t, int64(16), transfer.BlockHeight)
	assert.Equal(t, strings.ToLower(log.BlockHash), transfer.BlockHash)
}

func TestParseBlock_UniswapMultiTransfer(t *testing.T) {
	// A Uniswap-style multi-transfer tx yields N rows under one hash (T4 semantics)
	adapter := New(Config{
		NativeSymbol: "ETH",
		KnownTokens: map[string]string{
			"0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48": "USDC",
			"0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2": "WETH",
			"0x6b175474e89094c44da98b954eedeac495271d0f": "DAI",
		},
	})

	txHash := "0x4a2c5f1190bc1b94d932885408a0d33e9d8e7c10b78dfad09c31fa7d5314ad42"
	blockHash := "0xd4e56740f876aef8c010b86a40d5f56745a118d0906a34e69aec8c0db1cb8fa3"
	blockHeight := int64(100)

	rpcBlock := &RPCBlock{
		Number:     "0x64", // 100
		Hash:       blockHash,
		ParentHash: "0x88e96d4537bea4d9c05d12549907b32561d3bf31f45aae734cdc119f13406cb6",
		Transactions: []RPCTransaction{
			{
				Hash:             txHash,
				From:             "0x00000000000000000000000000000000000000aa",
				To:               strPtr("0x7a250d5630b4cf539739df2c5dacb4c659f2488d"), // Uniswap Router
				Value:            "0x0",
				TransactionIndex: "0x0",
			},
		},
	}

	// Uniswap swap router emits 3 Transfer events in a single tx:
	// 1. USDC transfer (logIndex 0)
	// 2. WETH transfer (logIndex 1)
	// 3. DAI transfer  (logIndex 2)
	logs := []RPCLog{
		{
			Address: "0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48", // USDC
			Topics: []string{
				erc20TransferTopic,
				"0x000000000000000000000000aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				"0x000000000000000000000000bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
			},
			Data:             "0x05f5e100", // 100,000,000 (100 USDC)
			BlockNumber:      "0x64",
			TransactionHash:  txHash,
			TransactionIndex: "0x0",
			BlockHash:        blockHash,
			LogIndex:         "0x0",
		},
		{
			Address: "0xc02aaa39b223fe8d0a0e5c4f27ead9083c756cc2", // WETH
			Topics: []string{
				erc20TransferTopic,
				"0x000000000000000000000000bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
				"0x000000000000000000000000cccccccccccccccccccccccccccccccccccccccc",
			},
			Data:             "0x0de0b6b3a7640000", // 1 WETH (10^18)
			BlockNumber:      "0x64",
			TransactionHash:  txHash,
			TransactionIndex: "0x0",
			BlockHash:        blockHash,
			LogIndex:         "0x1",
		},
		{
			Address: "0x6b175474e89094c44da98b954eedeac495271d0f", // DAI
			Topics: []string{
				erc20TransferTopic,
				"0x000000000000000000000000cccccccccccccccccccccccccccccccccccccccc",
				"0x000000000000000000000000dddddddddddddddddddddddddddddddddddddddd",
			},
			Data:             "0x0de0b6b3a7640000", // 1 DAI
			BlockNumber:      "0x64",
			TransactionHash:  txHash,
			TransactionIndex: "0x0",
			BlockHash:        blockHash,
			LogIndex:         "0x2",
		},
	}

	block, err := adapter.ParseBlock(rpcBlock, logs)
	require.NoError(t, err)
	require.NotNil(t, block)

	assert.Equal(t, blockHeight, block.Height)
	assert.Equal(t, blockHash, block.Hash)
	assert.Len(t, block.Transfers, 3, "Uniswap multi-transfer tx must yield exactly 3 transfer rows")

	// Verify all 3 share the same TxHash but have distinct EventIndex
	for i, tr := range block.Transfers {
		assert.Equal(t, txHash, tr.TxHash)
		assert.Equal(t, i, tr.EventIndex)
		assert.Equal(t, blockHash, tr.BlockHash)
		assert.Equal(t, blockHeight, tr.BlockHeight)
	}

	assert.Equal(t, "USDC", block.Transfers[0].Asset.Symbol)
	assert.Equal(t, "WETH", block.Transfers[1].Asset.Symbol)
	assert.Equal(t, "DAI", block.Transfers[2].Asset.Symbol)
}

func strPtr(s string) *string {
	return &s
}
