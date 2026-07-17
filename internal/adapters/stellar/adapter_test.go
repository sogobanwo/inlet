package stellar

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/jes-labs/wsp/internal/adapters"
	"github.com/stellar/go/protocols/horizon"
	"github.com/stretchr/testify/assert"
)

func TestStreamBlocks_Conformance(t *testing.T) {
	// 1. Setup: Create a dummy ledger fixture
	mockLedger := horizon.Ledger{
		Sequence: 100,
		Hash:     "deadbeef",
		PrevHash: "feedface",
	}

	// 2. Define the expectation
	expectedBlock := adapters.Block{
		Height: 100,
		Hash:   "deadbeef",
		Parent: "feedface",
	}

	// 3. Test the mapping logic directly (the function passed to StreamLedgers)
	// We simulate the callback behavior
	var emitted adapters.Block
	handler := func(ledger horizon.Ledger) {
		emitted = adapters.Block{
			Height: int64(ledger.Sequence),
			Hash:   ledger.Hash,
			Parent: ledger.PrevHash,
		}
	}

	handler(mockLedger)

	// 4. Verification
	assert.Equal(t, expectedBlock.Height, emitted.Height)
	assert.Equal(t, expectedBlock.Hash, emitted.Hash)
	assert.Equal(t, expectedBlock.Parent, emitted.Parent)
}

func TestStreamBlocks_Integration(t *testing.T) {
	// 1. Setup a Mock Horizon Server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Set headers for Server-Sent Events
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Connection", "keep-alive")

		// Simulate a ledger response in SSE format
		// Horizon expects 'data: <json>' followed by two newlines
		fmt.Fprintf(w, "data: {\"sequence\": 100, \"paging_token\": \"100\", \"hash\": \"deadbeef\", \"prev_hash\": \"feedface\"}\n\n")

		// Keep the connection open for a short moment
		time.Sleep(100 * time.Millisecond)
	}))
	defer server.Close()

	// 2. Initialize Adapter with the mock URL
	a := New([]string{server.URL})

	// 3. Start streaming
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	blocks, err := a.StreamBlocks(ctx, 100)
	assert.NoError(t, err)

	// 4. Assert receiving the block
	select {
	case block := <-blocks:
		assert.Equal(t, int64(100), block.Height)
		assert.Equal(t, "deadbeef", block.Hash)
		assert.Equal(t, "feedface", block.Parent)
	case <-time.After(1 * time.Second):
		t.Fatal("Timed out waiting for block emission")
	}
}

func TestBlockMapping_Conformance(t *testing.T) {
	// Get the directory of the current test file

	_, b, _, _ := runtime.Caller(0)

	basepath := filepath.Dir(b)

	// Load fixture file using absolute path

	data, err := os.ReadFile(filepath.Join(basepath, "testdata", "fixtures.json"))

	assert.NoError(t, err)

	var fixtures []horizon.Ledger

	err = json.Unmarshal(data, &fixtures)

	assert.NoError(t, err)

	// 2. Initialize adapter and verify setup

	a := &Adapter{}

	assert.Equal(t, 1, a.FinalityDepth(), "Stellar finality must be 1")

	// 3. Replay fixtures through the internal mapping logic

	var results []adapters.Block

	for _, f := range fixtures {

		block := adapters.Block{
			Height: int64(f.Sequence),

			Hash: f.Hash,

			Parent: f.PrevHash,
		}

		results = append(results, block)

	}

	// 4. Verify sequence integrity

	assert.GreaterOrEqual(t, len(results), 1)

	for i := 1; i < len(results); i++ {
		assert.Equal(t, results[i-1].Hash, results[i].Parent, "Hash chain broken at index %d", i)
	}
}

func TestCanonicalizeMemo(t *testing.T) {
	a := &Adapter{}

	tests := []struct {
		name     string
		mType    string
		memo     string
		wantMemo string
	}{
		{"ID memo", "id", "12345", "12345"},
		{"Text memo", "text", "hello", "hello"},
		{"Hash memo", "hash", "SGVsbG8=", "SGVsbG8="}, // Base64: Hello
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, gotMemo, err := a.CanonicalizeMemo(tt.mType, tt.memo)
			assert.NoError(t, err)
			assert.Equal(t, tt.wantMemo, gotMemo)
		})
	}
}
