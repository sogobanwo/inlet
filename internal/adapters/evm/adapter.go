// Package evm implements the JSON-RPC adapter for EVM chains (PRD §8, IMPLEMENTATION §3).
// Handles sequential block streaming, ERC-20 Transfer log parsing, native ETH transfers,
// and reorg detection (FR-ING-1/4, FR-ACC-2, FR-REO-1/2).
package evm

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/jes-labs/inlet/internal/adapters"
)

const (
	dialTimeout           = 10 * time.Second
	responseHeaderTimeout = 15 * time.Second
	defaultPollInterval   = 2 * time.Second
	defaultReconnectBase  = 1 * time.Second
	defaultReconnectMax   = 30 * time.Second

	// ERC-20 Transfer(address,address,uint256) topic hash
	erc20TransferTopic = "0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef"
	// ERC-20 symbol() selector: keccak256("symbol()")[0:4] = 0x95d89b41
	erc20SymbolSelector = "0x95d89b41"
)

type Config struct {
	URLs          []string
	ChainName     string
	NativeSymbol  string
	FinalityDepth int
	PollInterval  time.Duration
	ReconnectBase time.Duration
	ReconnectMax  time.Duration
	KnownTokens   map[string]string // contract lower -> symbol
}

type Adapter struct {
	cfg        Config
	httpClient *http.Client
	urlIdx     int
	mu         sync.Mutex

	// Cache for token symbols resolved via eth_call
	symbolCache sync.Map
}

func New(cfg Config) *Adapter {
	if cfg.NativeSymbol == "" {
		cfg.NativeSymbol = "ETH"
	}
	if cfg.FinalityDepth <= 0 {
		cfg.FinalityDepth = 12
	}
	if cfg.PollInterval <= 0 {
		cfg.PollInterval = defaultPollInterval
	}
	if cfg.ReconnectBase <= 0 {
		cfg.ReconnectBase = defaultReconnectBase
	}
	if cfg.ReconnectMax <= 0 {
		cfg.ReconnectMax = defaultReconnectMax
	}

	httpClient := &http.Client{
		Transport: &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   dialTimeout,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   dialTimeout,
			ResponseHeaderTimeout: responseHeaderTimeout,
			IdleConnTimeout:       90 * time.Second,
		},
	}

	a := &Adapter{
		cfg:        cfg,
		httpClient: httpClient,
	}

	if cfg.KnownTokens != nil {
		for contract, symbol := range cfg.KnownTokens {
			a.symbolCache.Store(strings.ToLower(contract), symbol)
		}
	}

	return a
}

// NormalizeAddress: EVM addresses are canonical lowercase (FR-ACC-2, T2).
func (a *Adapter) NormalizeAddress(addr string) string {
	return strings.ToLower(strings.TrimSpace(addr))
}

// CanonicalizeMemo: EVM does not support memos (FR-RTE-3, T11).
func (a *Adapter) CanonicalizeMemo(memoType, memo string) (string, string, error) {
	if memoType == "" && memo == "" {
		return "", "", nil
	}
	return "", "", errors.New("evm: chains do not support memos (supports_memo=false)")
}

// FinalityDepth returns the confirmations required for finality.
func (a *Adapter) FinalityDepth() int {
	return a.cfg.FinalityDepth
}

// Blocks streams sequential blocks starting from height `from`.
func (a *Adapter) Blocks(ctx context.Context, from int64) (<-chan adapters.Block, error) {
	return a.StreamBlocks(ctx, from)
}

// BlockHeader returns the block hash and parent hash for a height, satisfying BlockHeaderProvider.
func (a *Adapter) BlockHeader(ctx context.Context, height int64) (string, string, error) {
	block, err := a.GetBlockByNumber(ctx, height, false)
	if err != nil {
		return "", "", err
	}
	if block == nil {
		return "", "", errors.New("block not found")
	}
	return strings.ToLower(block.Hash), strings.ToLower(block.ParentHash), nil
}

