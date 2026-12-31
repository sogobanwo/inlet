package http

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/jes-labs/inlet/internal/entity"
)

// The same fixture feeds the SDK's client test, so a renamed field fails here
// instead of reaching customers as undefined.
func TestTransferWireFormat(t *testing.T) {
	want, err := os.ReadFile("../../../../fixtures/wire/transfer.json")
	require.NoError(t, err)

	route, memoType, memo, blockHash, height := "9e4f7f0a-6f0b-4c62-bb0a-3f2b8d1e7c22", "id", "1001", "ab12", int64(4192077)
	store := &fakeStore{getTransferFn: func(context.Context, string, string, string) (*entity.CustomerTransfer, error) {
		return &entity.CustomerTransfer{
			ID: "0b7c1c1e-2d57-4f0e-9a51-0f6f0d1c2b3a", Chain: "stellar",
			MonitoredAccountID: "5a0c3f52-8a0e-4a55-8d0c-0d3f3f0b9e11", DepositRouteID: &route,
			AssetID: "c1d2e3f4-0a1b-4c2d-8e3f-4a5b6c7d8e9f", AssetSymbol: "XLM", AssetDecimals: 7, AssetVerified: true,
			TxHash: "8c2f4e9a", From: "GFROM", To: "GTO", MemoType: &memoType, Memo: &memo,
			AmountRaw: "25000000", Status: "confirmed", BlockHeight: &height, BlockHash: &blockHash,
			Confirmations: 1, CreatedAt: time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC),
		}, nil
	}}
	c, rec := newTestContext("GET", "/v1/transfers/any", nil,
		&CustomerIdentity{UserID: "user-1", Environment: "sandbox"}, gin.Params{{Key: "id", Value: "any"}})
	(&Handlers{Store: store}).getTransfer(c)

	require.Equal(t, http.StatusOK, rec.Code)
	require.JSONEq(t, string(want), rec.Body.String())
}
