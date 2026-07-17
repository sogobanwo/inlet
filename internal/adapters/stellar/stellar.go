// Package stellar is the Phase-1 adapter stub (PRD §8). Wire Horizon
// streaming into Blocks per IMPLEMENTATION.md §4.
package stellar

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/jes-labs/wsp/internal/adapters"
	"github.com/stellar/go/clients/horizonclient"
)

type Adapter struct {
	clients []*horizonclient.Client
	urls    []string
}

func New(urls []string) *Adapter {
	clients := make([]*horizonclient.Client, len(urls))
	for i, url := range urls {
		clients[i] = &horizonclient.Client{
			HorizonURL: url,
			HTTP:       &http.Client{Timeout: 10 * time.Second},
		}
	}
	return &Adapter{
		clients: clients,
		urls:    urls,
	}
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

func (a *Adapter) Blocks(_ context.Context, _ int64) (<-chan adapters.Block, error) {
	return nil, errors.New("stellar adapter: Blocks not implemented — see IMPLEMENTATION.md §4")
}

// NormalizeAddress: strkeys are case-sensitive — identity, never fold (T10).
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

// FinalityDepth: Stellar ledgers are final on close.
func (a *Adapter) FinalityDepth() int { return 1 }
