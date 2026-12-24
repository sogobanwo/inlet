// Package stellar streams ledgers and their payments from Horizon
// (IMPLEMENTATION.md §4).
package stellar

import (
	"context"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/jes-labs/inlet/internal/adapters"
	"github.com/stellar/go/clients/horizonclient"
	"github.com/stellar/go/protocols/horizon"
)

const (
	dialTimeout           = 10 * time.Second
	responseHeaderTimeout = 15 * time.Second

	// Stellar closes a ledger roughly every 5s. Going this long without one
	// means the connection is stalled (half-open TCP, a proxy that dropped us
	// silently), not that the chain is quiet. This replaces the accidental
	// stall detection the old overall Client.Timeout provided.
	defaultStreamIdleTimeout = 30 * time.Second

	defaultReconnectBaseDelay = time.Second
	defaultReconnectMaxDelay  = 30 * time.Second
)

type Adapter struct {
	clients []*horizonclient.Client
	urls    []string

	// Tunables. Zero values fall back to the defaults above so a directly
	// constructed Adapter is safe; tests shorten them.
	idleTimeout   time.Duration
	reconnectBase time.Duration
	reconnectMax  time.Duration
}

// newStreamingHTTPClient builds a client for long-lived SSE streams. It must
// NOT set http.Client.Timeout: that bounds the whole response body, which for
// a stream is the lifetime of the stream. Connection setup is bounded by the
// transport timeouts; liveness is bounded by the idle watchdog in
// StreamBlocks.
func newStreamingHTTPClient() *http.Client {
	return &http.Client{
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
}

// contextHTTP binds every request to ctx. horizonclient builds its streaming
// request without the caller's context and only checks it between lines, so a
// silent connection would otherwise never notice being cancelled.
type contextHTTP struct {
	horizonclient.HTTP
	ctx context.Context
}

func (c contextHTTP) Do(req *http.Request) (*http.Response, error) {
	return c.HTTP.Do(req.WithContext(c.ctx))
}

func New(urls []string) *Adapter {
	clients := make([]*horizonclient.Client, len(urls))
	for i, url := range urls {
		clients[i] = &horizonclient.Client{
			HorizonURL: url,
			HTTP:       newStreamingHTTPClient(),
		}
	}
	return &Adapter{
		clients: clients,
		urls:    urls,
	}
}

func (a *Adapter) streamIdleTimeout() time.Duration {
	if a.idleTimeout > 0 {
		return a.idleTimeout
	}
	return defaultStreamIdleTimeout
}

func (a *Adapter) reconnectBounds() (time.Duration, time.Duration) {
	base, max := a.reconnectBase, a.reconnectMax
	if base <= 0 {
		base = defaultReconnectBaseDelay
	}
	if max <= 0 {
		max = defaultReconnectMaxDelay
	}
	return base, max
}

// executeWithFailover rotates through configured Horizon providers sequentially if an action fails.
func (a *Adapter) executeWithFailover(ctx context.Context, action func(client *horizonclient.Client) error) error {
	var lastErr error

	for i, client := range a.clients {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		err := action(client)
		if err == nil {
			return nil
		}

		lastErr = err
		// Contextual warning for infrastructure rotation log tracking
		fmt.Printf("[WARN] Horizon provider failed: %s. Error: %v. Rotating to fallback...\n", a.urls[i], err)
	}

	return fmt.Errorf("all configured Horizon providers failed. Last error: %w", lastErr)
}

func (a *Adapter) Blocks(ctx context.Context, startHeight int64) (<-chan adapters.Block, error) {
	return a.StreamBlocks(ctx, startHeight)
}

// NormalizeAddress: strkeys are case-sensitive  identity, never fold (T10).
func (a *Adapter) NormalizeAddress(addr string) string { return addr }

// CanonicalizeMemo enforces the platform encodings (FR-RTE-4):
//   - id:   decimal uint64, no leading zeros
//   - text: byte-exact passthrough (NEVER case-folded)
//   - hash/return: canonical std base64 (Horizon's encoding), round-tripped
func (a *Adapter) CanonicalizeMemo(memoType, memo string) (string, string, error) {
	switch memoType {
	case "id":
		n, err := strconv.ParseUint(memo, 10, 64)
		if err != nil {
			return "", "", fmt.Errorf("stellar: invalid id memo %q: %w", memo, err)
		}
		return memoType, strconv.FormatUint(n, 10), nil
	case "text":
		return memoType, memo, nil
	case "hash", "return":
		raw, err := base64.StdEncoding.DecodeString(memo)
		if err != nil {
			return "", "", fmt.Errorf("stellar: invalid %s memo: %w", memoType, err)
		}
		return memoType, base64.StdEncoding.EncodeToString(raw), nil
	default:
		return "", "", fmt.Errorf("stellar: unknown memo type %q", memoType)
	}
}

// Horizon ledger paging tokens are sequence << 32 (verified against the
// Horizon ledgers API: sequence 1 -> 4294967296, sequence 2 -> 8589934592).
const ledgerCursorShift = 32

// cursorForHeight returns the Horizon cursor whose NEXT record is ledger
// `from` (inclusive). Cursors are exclusive, so we point at from-1. With no
// cursor Horizon streams from the earliest ledger it has.
func cursorForHeight(from int64) string {
	if from <= 1 {
		return ""
	}
	return strconv.FormatInt((from-1)<<ledgerCursorShift, 10)
}

func (a *Adapter) StreamBlocks(ctx context.Context, startHeight int64) (<-chan adapters.Block, error) {
	blockChan := make(chan adapters.Block)

	go func() {
		defer close(blockChan)

		cursor := cursorForHeight(startHeight)
		idleTimeout := a.streamIdleTimeout()
		baseDelay, maxDelay := a.reconnectBounds()
		delay := baseDelay

		for attempt := 0; ; {
			client := a.clients[attempt%len(a.clients)]

			streamCtx, cancel := context.WithCancel(ctx)
			streamReq := horizonclient.LedgerRequest{
				Cursor: cursor,
				Order:  horizonclient.OrderAsc,
			}

			// Stall watchdog: cancel the stream if no ledger arrives in time.
			// stalled lets us report this distinctly from a normal cancel.
			var stalled atomic.Bool
			idle := time.AfterFunc(idleTimeout, func() {
				stalled.Store(true)
				cancel()
			})
			progressed := false
			// Once one ledger is not delivered, ignore everything the stream
			// has buffered behind it: emitting a later ledger would move the
			// cursor past deposits nobody has seen.
			dropped := false
			var fetchErr error

			stream := &horizonclient.Client{
				HorizonURL: client.HorizonURL,
				HTTP:       contextHTTP{HTTP: client.HTTP, ctx: streamCtx},
			}
			err := stream.StreamLedgers(streamCtx, streamReq, func(ledger horizon.Ledger) {
				if dropped {
					return
				}
				idle.Reset(idleTimeout)
				block := adapters.Block{
					Height: int64(ledger.Sequence),
					Hash:   ledger.Hash,
					Parent: ledger.PrevHash,
				}
				if ledger.SuccessfulTransactionCount > 0 {
					block.Transfers, fetchErr = a.ledgerTransfers(client, ledger)
					if fetchErr != nil {
						dropped = true
						cancel()
						return
					}
				}
				// Never block forever on a consumer that has stopped
				// reading (halt cancels the stream context).
				select {
				case blockChan <- block:
					cursor = ledger.PagingToken()
					progressed = true
				case <-streamCtx.Done():
					dropped = true
				}
			})

			idle.Stop()
			cancel()
			if ctx.Err() != nil {
				return
			}

			switch {
			case fetchErr != nil:
				fmt.Printf("[WARN] Stellar payments fetch failed: %v. Retrying the same ledger in %s...\n", fetchErr, delay)
			case stalled.Load():
				fmt.Printf("[WARN] Stellar stream stalled: no ledger for %s. Reconnecting in %s...\n", idleTimeout, delay)
			case err != nil:
				fmt.Printf("[WARN] Stellar stream error: %v. Reconnecting in %s...\n", err, delay)
			}

			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}

			// A stream that delivered ledgers was healthy: reset the backoff.
			// One that failed without progress backs off, up to the cap, and
			// moves to the next provider (paging tokens are the same on all).
			if progressed {
				delay = baseDelay
			} else {
				attempt++
				if delay *= 2; delay > maxDelay {
					delay = maxDelay
				}
			}
		}
	}()

	return blockChan, nil
}

// LatestLedger returns the newest ledger any configured provider has ingested.
func (a *Adapter) LatestLedger(ctx context.Context) (int64, error) {
	var latest int64
	err := a.executeWithFailover(ctx, func(client *horizonclient.Client) error {
		root, err := client.Root()
		if err == nil {
			latest = int64(root.HorizonSequence)
		}
		return err
	})
	return latest, err
}

// FinalityDepth: Stellar ledgers are final on close.
func (a *Adapter) FinalityDepth() int { return 1 }
