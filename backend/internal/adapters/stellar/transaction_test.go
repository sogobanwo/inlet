package stellar

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/jes-labs/inlet/internal/adapters"
)

func horizonWith(t *testing.T, payments string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/transactions/abc/payments" && payments != "":
			_, _ = fmt.Fprint(w, payments)
		case r.URL.Path == "/ledgers/100":
			_, _ = fmt.Fprint(w, `{"sequence":100,"hash":"h100","closed_at":"2026-01-02T03:04:05Z"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = fmt.Fprint(w, `{"type":"https://stellar.org/horizon-errors/not_found","title":"Resource Missing","status":404}`)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// A recovered transfer must be identical to the one the live stream would have
// recorded, or the two would not deduplicate.
func TestFindTransaction_MatchesTheLiveStream(t *testing.T) {
	server := horizonWith(t, page(paymentJSON(100, 3, `"memo_type":"id","memo":"1001"`)))
	block, closedAt, err := New([]string{server.URL}).FindTransaction(context.Background(), "abc")
	require.NoError(t, err)
	require.Equal(t, "2026-01-02T03:04:05Z", closedAt.UTC().Format("2006-01-02T15:04:05Z"))
	require.Len(t, block.Transfers, 1)
	got := block.Transfers[0]
	require.Equal(t, 2, got.EventIndex)
	require.Equal(t, "1001", *got.Memo)
	require.Equal(t, "h100", got.BlockHash)
	require.Equal(t, int64(100), block.Height)
}

// Horizon returns the payments of failed transactions here. They moved no money.
func TestFindTransaction_FailedTransactionIsNotADeposit(t *testing.T) {
	failed := strings.ReplaceAll(paymentJSON(100, 1, `"memo_type":"none"`), `successful":true`, `successful":false`)
	server := horizonWith(t, page(failed))
	_, _, err := New([]string{server.URL}).FindTransaction(context.Background(), "abc")
	require.ErrorIs(t, err, adapters.ErrTransactionNotFound)
}

func TestFindTransaction_Providers(t *testing.T) {
	missing := horizonWith(t, "").URL
	has := horizonWith(t, page(paymentJSON(100, 1, `"memo_type":"none"`))).URL
	down := httptest.NewServer(nil)
	down.Close()

	_, _, err := New([]string{missing, has}).FindTransaction(context.Background(), "abc")
	require.NoError(t, err, "a later provider may have older history")

	_, _, err = New([]string{missing}).FindTransaction(context.Background(), "abc")
	require.ErrorIs(t, err, adapters.ErrTransactionNotFound)

	_, _, err = New([]string{down.URL, missing}).FindTransaction(context.Background(), "abc")
	require.Error(t, err)
	require.NotErrorIs(t, err, adapters.ErrTransactionNotFound, "an unreachable provider is not proof of absence")
}

// Horizon's own field names, so a renamed field cannot silently drop the ID.
func TestFindTransaction_KeepsMuxedIDAlongsideMemo(t *testing.T) {
	const base = "GA33H6TKSZPCSRPZ25DDJCUUVWLATYNUMNPNRJTKQITKFBBYOQULIHC3"
	for _, tc := range []struct{ txMemo, wantMemo string }{
		{`"memo_type":"none"`, "1001"},
		{`"memo_type":"id","memo":"1002"`, "1002"},
	} {
		server := horizonWith(t, `{"_embedded":{"records":[{"id":"429496733697","paging_token":"429496733697","type":"payment","type_i":1,
			"transaction_hash":"abc","transaction_successful":true,"asset_type":"native","amount":"1.0000000",
			"from":"`+base+`","to":"`+base+`",
			"to_muxed":"MA33H6TKSZPCSRPZ25DDJCUUVWLATYNUMNPNRJTKQITKFBBYOQULIAAAAAAAAAAD5FEIG","to_muxed_id":"1001",
			"transaction":{"hash":"abc","successful":true,"ledger":100,`+tc.txMemo+`}}]}}`)
		block, _, err := New([]string{server.URL}).FindTransaction(context.Background(), "abc")
		require.NoError(t, err)
		require.Len(t, block.Transfers, 1)
		got := block.Transfers[0]
		require.Equal(t, base, got.To)
		require.Equal(t, "1001", *got.MuxedID)
		require.Equal(t, "id", *got.MemoType)
		require.Equal(t, tc.wantMemo, *got.Memo)
	}
}
