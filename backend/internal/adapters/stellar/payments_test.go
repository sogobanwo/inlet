package stellar

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stellar/go/protocols/horizon"
	"github.com/stretchr/testify/require"
)

const (
	testFrom = "GAAZI4TCR3TY5OJHCTJC2A4QSY6CJWJH5IAJTGKIN2ER7LBNVKOCCWN7"
	testTo   = "GBRPYHIL2CI3FNQ4BXLFMNDLFJUNPU2HY3ZMFSHONUCEOASW7QC7OX2H"
)

func paymentJSON(ledger, op int, memo string) string {
	id := int64(ledger)<<32 | 1<<12 | int64(op)
	return fmt.Sprintf(`{"id":"%d","paging_token":"%d","type":"payment","type_i":1,"transaction_successful":true,
		"asset_type":"native","from":%q,"to":%q,"amount":"2.5000000",
		"transaction":{"hash":"tx%d","successful":true,"ledger":%d,%s}}`, id, id, testFrom, testTo, ledger, ledger, memo)
}

func page(records ...string) string {
	return `{"_embedded":{"records":[` + strings.Join(records, ",") + `]}}`
}

// Horizon fails once on ledger 100's payments while ledger 101 is already
// buffered. Both must still arrive, in order, with their transfers.
func TestStreamBlocks_DeliversPaymentsAndNeverSkipsALedger(t *testing.T) {
	var calls atomic.Int32
	full := make([]string, paymentsPageLimit)
	for i := range full {
		full[i] = paymentJSON(100, i+1, `"memo_type":"id","memo":"1001"`)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ledgers":
			w.Header().Set("Content-Type", "text/event-stream")
			for _, seq := range []int64{100, 101} {
				_, _ = fmt.Fprintf(w, "data: {\"sequence\":%d,\"paging_token\":\"%d\",\"hash\":\"h%d\",\"successful_transaction_count\":%d}\n\n", seq, seq<<32, seq, 101-seq)
			}
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case "/ledgers/100/payments":
			switch {
			case calls.Add(1) == 1:
				w.WriteHeader(http.StatusInternalServerError)
			case r.URL.Query().Get("cursor") == "":
				_, _ = fmt.Fprint(w, page(full...))
			default:
				_, _ = fmt.Fprint(w, page(paymentJSON(100, paymentsPageLimit+5, `"memo_type":"none"`)))
			}
		default:
			t.Errorf("unexpected request %s", r.URL)
		}
	}))
	defer server.Close()

	a := New([]string{server.URL})
	a.reconnectBase = 10 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	blocks, err := a.Blocks(ctx, 100)
	require.NoError(t, err)

	first, second := <-blocks, <-blocks
	require.Equal(t, int64(100), first.Height)
	require.Len(t, first.Transfers, paymentsPageLimit+1)
	require.Equal(t, 0, first.Transfers[0].EventIndex)
	require.Equal(t, "1001", *first.Transfers[0].Memo)
	require.Equal(t, "25000000", first.Transfers[0].AmountRaw.String())
	last := first.Transfers[paymentsPageLimit]
	require.Equal(t, paymentsPageLimit+4, last.EventIndex, "index is the position in the transaction, not in the page")
	require.Nil(t, last.Memo)
	require.Equal(t, int64(101), second.Height)
	require.Empty(t, second.Transfers)
}

func TestTextMemo_UnstorableBytesAreEncoded(t *testing.T) {
	for _, tc := range []struct{ memoBytes, wantType, wantMemo string }{
		{"aGVsbG8=", "text", "hello"},
		{"/w==", "text_base64", "/w=="}, // invalid UTF-8
		{"YQBi", "text_base64", "YQBi"}, // contains NUL
	} {
		record := paymentJSON(1, 1, fmt.Sprintf(`"memo_type":"text","memo":"x","memo_bytes":%q`, tc.memoBytes))
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprint(w, page(record))
		}))
		a := New([]string{server.URL})
		got, err := a.ledgerTransfers(a.clients[0], horizon.Ledger{Sequence: 1})
		server.Close()
		require.NoError(t, err)
		require.Equal(t, tc.wantType, *got[0].MemoType)
		require.Equal(t, tc.wantMemo, *got[0].Memo)
	}
}

// The first connection opens and then goes silent, as a dropped proxy or
// half-open TCP connection does. The watchdog must abandon it.
func TestStreamBlocks_RecoversFromSilentConnection(t *testing.T) {
	var conns atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		if conns.Add(1) > 1 {
			_, _ = fmt.Fprint(w, "data: {\"sequence\":7,\"paging_token\":\"30064771072\",\"hash\":\"h7\"}\n\n")
		}
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer server.Close()

	a := New([]string{server.URL})
	a.idleTimeout, a.reconnectBase = 200*time.Millisecond, 10*time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	blocks, err := a.Blocks(ctx, 7)
	require.NoError(t, err)

	block, ok := <-blocks
	require.True(t, ok, "stream never recovered")
	require.Equal(t, int64(7), block.Height)
}
