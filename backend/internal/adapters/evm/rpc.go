package evm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type RPCRequest struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  []any  `json:"params"`
	ID      int    `json:"id"`
}

type RPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	Result  json.RawMessage `json:"result"`
	Error   *RPCError       `json:"error,omitempty"`
	ID      int             `json:"id"`
}

type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *RPCError) Error() string {
	return fmt.Sprintf("rpc error (code %d): %s", e.Code, e.Message)
}

type RPCBlock struct {
	Number       string           `json:"number"`
	Hash         string           `json:"hash"`
	ParentHash   string           `json:"parentHash"`
	Transactions []RPCTransaction `json:"transactions"`
}

type RPCTransaction struct {
	Hash             string  `json:"hash"`
	From             string  `json:"from"`
	To               *string `json:"to"`
	Value            string  `json:"value"`
	TransactionIndex string  `json:"transactionIndex"`
	Input            string  `json:"input"`
}

type RPCLog struct {
	Address          string   `json:"address"`
	Topics           []string `json:"topics"`
	Data             string   `json:"data"`
	BlockNumber      string   `json:"blockNumber"`
	TransactionHash  string   `json:"transactionHash"`
	TransactionIndex string   `json:"transactionIndex"`
	BlockHash        string   `json:"blockHash"`
	LogIndex         string   `json:"logIndex"`
	Removed          bool     `json:"removed"`
}

type LogFilter struct {
	FromBlock string     `json:"fromBlock"`
	ToBlock   string     `json:"toBlock"`
	Topics    [][]string `json:"topics,omitempty"`
}

// Call executes an RPC request with failover across configured URLs.
func (a *Adapter) Call(ctx context.Context, method string, params []any, out any) error {
	a.mu.Lock()
	urls := a.cfg.URLs
	startIdx := a.urlIdx
	a.mu.Unlock()

	if len(urls) == 0 {
		return errors.New("evm: no RPC URLs configured")
	}

	reqBody, err := json.Marshal(RPCRequest{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
		ID:      1,
	})
	if err != nil {
		return fmt.Errorf("marshal rpc request: %w", err)
	}

	var lastErr error
	for i := 0; i < len(urls); i++ {
		idx := (startIdx + i) % len(urls)
		url := urls[idx]

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(reqBody))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := a.httpClient.Do(req)
		if err != nil {
			lastErr = err
			continue
		}

		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}

		if resp.StatusCode != http.StatusOK {
			lastErr = fmt.Errorf("http %d: %s", resp.StatusCode, string(body))
			continue
		}

		var rpcResp RPCResponse
		if err := json.Unmarshal(body, &rpcResp); err != nil {
			lastErr = fmt.Errorf("unmarshal rpc response: %w", err)
			continue
		}

		if rpcResp.Error != nil {
			return rpcResp.Error
		}

		if out != nil && len(rpcResp.Result) > 0 && string(rpcResp.Result) != "null" {
			if err := json.Unmarshal(rpcResp.Result, out); err != nil {
				return fmt.Errorf("unmarshal result: %w", err)
			}
		}

		// Update working URL index
		a.mu.Lock()
		a.urlIdx = idx
		a.mu.Unlock()

		return nil
	}

	return fmt.Errorf("all %d configured evm rpc providers failed. Last error: %w", len(urls), lastErr)
}

func (a *Adapter) GetBlockNumber(ctx context.Context) (int64, error) {
	var hexNum string
	if err := a.Call(ctx, "eth_blockNumber", []any{}, &hexNum); err != nil {
		return 0, err
	}
	return parseHexInt64(hexNum)
}

func (a *Adapter) GetBlockByNumber(ctx context.Context, height int64, fullTx bool) (*RPCBlock, error) {
	hexHeight := fmt.Sprintf("0x%x", height)
	var block RPCBlock
	if err := a.Call(ctx, "eth_getBlockByNumber", []any{hexHeight, fullTx}, &block); err != nil {
		return nil, err
	}
	if block.Hash == "" {
		return nil, nil // Block not mined yet
	}
	return &block, nil
}

func (a *Adapter) GetLogs(ctx context.Context, filter LogFilter) ([]RPCLog, error) {
	var logs []RPCLog
	if err := a.Call(ctx, "eth_getLogs", []any{filter}, &logs); err != nil {
		return nil, err
	}
	return logs, nil
}

func parseHexInt64(s string) (int64, error) {
	clean := strings.TrimPrefix(s, "0x")
	if clean == "" {
		return 0, nil
	}
	return strconv.ParseInt(clean, 16, 64)
}

func parseHexInt(s string) (int, error) {
	clean := strings.TrimPrefix(s, "0x")
	if clean == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(clean, 16, 32)
	return int(n), err
}
