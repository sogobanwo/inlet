// Package stellar is the Phase-1 adapter stub (PRD §8). Wire Horizon
// streaming into Blocks per IMPLEMENTATION.md §4.
package stellar

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"

	"github.com/jes-labs/wsp/internal/adapters"
)

type Adapter struct {
	Horizon string
}

func New(horizon string) *Adapter { return &Adapter{Horizon: horizon} }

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
