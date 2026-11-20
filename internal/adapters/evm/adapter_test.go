package evm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(req *http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestAdapter_StreamBlocks_MockRPC(t *testing.T) {
	blockHash := "0xd4e56740f876aef8c010b86a40d5f56745a118d0906a34e69aec8c0db1cb8fa3"
	parentHash := "0x88e96d4537bea4d9c05d12549907b32561d3bf31f45aae734cdc119f13406cb6"

	mockTransport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var req RPCRequest
		err := json.NewDecoder(r.Body).Decode(&req)
		if err != nil {
			return &http.Response{StatusCode: http.StatusBadRequest}, nil
		}

		var result json.RawMessage
		switch req.Method {
		case "eth_getBlockByNumber":
			block := RPCBlock{
				Number:     "0xa", // 10
				Hash:       blockHash,
				ParentHash: parentHash,
				Transactions: []RPCTransaction{
					{
						Hash:  "0x1111111111111111111111111111111111111111111111111111111111111111",
						From:  "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
						To:    strPtr("0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"),
						Value: "0xde0b6b3a7640000", // 1 ETH
					},
				},
			}
			result, _ = json.Marshal(block)

		case "eth_getLogs":
			logs := []RPCLog{
				{
					Address: "0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48",
					Topics: []string{
						erc20TransferTopic,
						"0x000000000000000000000000cccccccccccccccccccccccccccccccccccccccc",
						"0x000000000000000000000000dddddddddddddddddddddddddddddddddddddddd",
					},
					Data:            "0x5f5e100", // 100 USDC
					BlockNumber:     "0xa",
					TransactionHash: "0x2222222222222222222222222222222222222222222222222222222222222222",
					BlockHash:       blockHash,
					LogIndex:        "0x0",
				},
			}
			result, _ = json.Marshal(logs)

		default:
			return &http.Response{
				StatusCode: http.StatusBadRequest,
				Body:       io.NopCloser(bytes.NewReader([]byte("unsupported method"))),
			}, nil
		}

		respBytes, _ := json.Marshal(RPCResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  result,
		})

		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewReader(respBytes)),
		}, nil
	})

	adapter := New(Config{
		URLs:          []string{"http://mock-rpc-node"},
		NativeSymbol:  "ETH",
		PollInterval:  10 * time.Millisecond,
		ReconnectBase: 10 * time.Millisecond,
	})
	adapter.httpClient = &http.Client{Transport: mockTransport}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	blocks, err := adapter.Blocks(ctx, 10)
	require.NoError(t, err)

	select {
	case block, ok := <-blocks:
		require.True(t, ok)
		assert.Equal(t, int64(10), block.Height)
		assert.Equal(t, blockHash, block.Hash)
		assert.Equal(t, parentHash, block.Parent)
		assert.Len(t, block.Transfers, 2) // 1 native transfer + 1 ERC-20 transfer
	case <-ctx.Done():
		t.Fatal("timed out waiting for block emission")
	}
}

func TestAdapter_Failover(t *testing.T) {
	mockTransport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "failing-rpc" {
			return &http.Response{
				StatusCode: http.StatusInternalServerError,
				Body:       io.NopCloser(bytes.NewReader([]byte("node error"))),
			}, nil
		}
		// healthy-rpc
		respBytes, _ := json.Marshal(RPCResponse{
			JSONRPC: "2.0",
			ID:      1,
			Result:  json.RawMessage(`"0x100"`),
		})
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(bytes.NewReader(respBytes)),
		}, nil
	})

	adapter := New(Config{
		URLs: []string{"http://failing-rpc", "http://healthy-rpc"},
	})
	adapter.httpClient = &http.Client{Transport: mockTransport}

	height, err := adapter.GetBlockNumber(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(256), height)
}
