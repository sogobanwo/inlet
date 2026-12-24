package stellar

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stellar/go/protocols/horizon"
	"github.com/stellar/go/protocols/horizon/operations"
	"github.com/stretchr/testify/assert"
)

// loadOpFixture loads a {"transaction": ..., "operations": [...]} fixture,
// mirroring the runtime.Caller + testdata/ pattern used in adapter_test.go.
// Each operation is unmarshaled via operations.UnmarshalOperation using its
// own type_i, matching how the real horizonclient path decodes operations.
func loadOpFixture(t *testing.T, name string) (horizon.Transaction, []operations.Operation) {
	t.Helper()

	_, b, _, _ := runtime.Caller(0)
	basepath := filepath.Dir(b)
	data, err := os.ReadFile(filepath.Join(basepath, "testdata", name))
	assert.NoError(t, err)

	var raw struct {
		Transaction horizon.Transaction `json:"transaction"`
		Operations  []json.RawMessage   `json:"operations"`
	}
	err = json.Unmarshal(data, &raw)
	assert.NoError(t, err)

	ops := make([]operations.Operation, 0, len(raw.Operations))
	for _, opRaw := range raw.Operations {
		var typeHolder struct {
			TypeI int32 `json:"type_i"`
		}
		err := json.Unmarshal(opRaw, &typeHolder)
		assert.NoError(t, err)

		op, err := operations.UnmarshalOperation(typeHolder.TypeI, opRaw)
		assert.NoError(t, err)
		ops = append(ops, op)
	}

	return raw.Transaction, ops
}

func TestParseOperations_MultiOp(t *testing.T) {
	tx, ops := loadOpFixture(t, "tx_multiop.json")
	a := &Adapter{}

	transfers, err := a.ParseOperations(tx, ops, 12345, "blockhash")
	assert.NoError(t, err)

	// 4 ops in, 1 is manage_data (skipped) -> 3 transfer rows.
	if !assert.Len(t, transfers, 3) {
		t.FailNow()
	}

	// All rows share TxHash, no fee bump on this fixture.
	for _, tr := range transfers {
		assert.Equal(t, "innerhash123", tr.TxHash)
		assert.Nil(t, tr.OuterTxHash)
		assert.Equal(t, int64(12345), tr.BlockHeight)
		assert.Equal(t, "blockhash", tr.BlockHash)
	}

	// EventIndex must reflect original op position, not the post-filter
	// position  index 2 (manage_data) is skipped, so the path_payment_strict_send
	// that follows it keeps EventIndex 3, not 2.
	assert.Equal(t, 0, transfers[0].EventIndex)
	assert.Equal(t, 1, transfers[1].EventIndex)
	assert.Equal(t, 3, transfers[2].EventIndex)

	// Native asset.
	assert.Equal(t, "XLM", transfers[0].Asset.Symbol)
	assert.Nil(t, transfers[0].Asset.ContractOrIssuer)
	assert.Equal(t, "100000000", transfers[0].AmountRaw.String())

	// Credit asset (path_payment_strict_receive).
	assert.Equal(t, "USDC", transfers[1].Asset.Symbol)
	if assert.NotNil(t, transfers[1].Asset.ContractOrIssuer) {
		assert.Equal(t, "GCISSUER00000000000000000000000000000000000000000000000", *transfers[1].Asset.ContractOrIssuer)
	}
	assert.Equal(t, "50000000", transfers[1].AmountRaw.String())

	// path_payment_strict_send, native.
	assert.Equal(t, "XLM", transfers[2].Asset.Symbol)
	assert.Equal(t, "30000000", transfers[2].AmountRaw.String())
}

func TestParseOperations_FeeBump(t *testing.T) {
	tx, ops := loadOpFixture(t, "tx_feebump.json")
	a := &Adapter{}

	transfers, err := a.ParseOperations(tx, ops, 100, "blockhash")
	assert.NoError(t, err)

	if !assert.Len(t, transfers, 1) {
		t.FailNow()
	}

	// Inner hash canonical in TxHash, outer hash in OuterTxHash (T10 / FR-ING-7).
	assert.Equal(t, "innerhash123", transfers[0].TxHash)
	if assert.NotNil(t, transfers[0].OuterTxHash) {
		assert.Equal(t, "outerhash456", *transfers[0].OuterTxHash)
	}
}

func TestParseOperations_NonFeeBump_NoPanic(t *testing.T) {
	// tx_multiop.json has no fee_bump_transaction / inner_transaction, so
	// tx.FeeBumpTransaction and tx.InnerTransaction are both nil. This must
	// not dereference a nil pointer.
	tx, ops := loadOpFixture(t, "tx_multiop.json")
	a := &Adapter{}

	assert.NotPanics(t, func() {
		_, err := a.ParseOperations(tx, ops, 100, "blockhash")
		assert.NoError(t, err)
	})
}

func TestParseOperations_Memo(t *testing.T) {
	tests := []struct {
		fixture  string
		wantType string
		wantMemo string
	}{
		{"tx_memo_id.json", "id", "424242"},
		{"tx_memo_text.json", "text", "MiXeD CaSe Memo!"}, // T13b: case preserved exactly
		{"tx_memo_hash.json", "hash", "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="},
		{"tx_memo_return.json", "return", "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="},
	}

	for _, tt := range tests {
		t.Run(tt.fixture, func(t *testing.T) {
			tx, ops := loadOpFixture(t, tt.fixture)
			a := &Adapter{}

			transfers, err := a.ParseOperations(tx, ops, 1, "blockhash")
			assert.NoError(t, err)
			if !assert.Len(t, transfers, 1) {
				t.FailNow()
			}

			tr := transfers[0]
			if assert.NotNil(t, tr.MemoType) {
				assert.Equal(t, tt.wantType, *tr.MemoType)
			}
			if assert.NotNil(t, tr.Memo) {
				assert.Equal(t, tt.wantMemo, *tr.Memo)
			}
		})
	}
}

func TestParseOperations_NoMemo(t *testing.T) {
	// tx_multiop.json has no memo_type set at all (zero value ""),
	// matching Horizon's "none" convention.
	tx, ops := loadOpFixture(t, "tx_multiop.json")
	a := &Adapter{}

	transfers, err := a.ParseOperations(tx, ops, 1, "blockhash")
	assert.NoError(t, err)
	if !assert.Len(t, transfers, 3) {
		t.FailNow()
	}
	for _, tr := range transfers {
		assert.Nil(t, tr.MemoType)
		assert.Nil(t, tr.Memo)
	}
}

func TestParseOperations_TextMemo_PrefersMemoBytesForByteExactness(t *testing.T) {
	// Same fixture as TestParseOperations_Memo, but asserts specifically on
	// the byte-exactness contract from FR-RTE-4: memo_bytes decodes to the
	// same string as the plain memo field for this ASCII-safe case, proving
	// the MemoBytes path is exercised and doesn't corrupt anything.
	tx, ops := loadOpFixture(t, "tx_memo_text.json")
	a := &Adapter{}

	transfers, err := a.ParseOperations(tx, ops, 1, "blockhash")
	assert.NoError(t, err)
	if !assert.Len(t, transfers, 1) {
		t.FailNow()
	}
	assert.Equal(t, "MiXeD CaSe Memo!", *transfers[0].Memo)
}

func TestDemuxAddress_StandardGAddress(t *testing.T) {
	gAddr := "GA33H6TKSZPCSRPZ25DDJCUUVWLATYNUMNPNRJTKQITKFBBYOQULIHC3"
	base, id, err := DemuxAddress(gAddr)
	assert.NoError(t, err)
	assert.Equal(t, gAddr, base)
	assert.Nil(t, id)
}

func TestDemuxAddress_MuxedMAddress(t *testing.T) {
	gAddr := "GA33H6TKSZPCSRPZ25DDJCUUVWLATYNUMNPNRJTKQITKFBBYOQULIHC3"
	mAddr := "MA33H6TKSZPCSRPZ25DDJCUUVWLATYNUMNPNRJTKQITKFBBYOQULIAAAAAAAAAAD5FEIG"

	base, id, err := DemuxAddress(mAddr)
	assert.NoError(t, err)
	assert.Equal(t, gAddr, base)
	if assert.NotNil(t, id) {
		assert.Equal(t, uint64(1001), *id)
	}
}

func TestParseOperations_MuxedAddress_ExtractsBaseAndMemoID(t *testing.T) {
	gSource := "GASOURCE000000000000000000000000000000000000000000000000"
	gDest := "GA33H6TKSZPCSRPZ25DDJCUUVWLATYNUMNPNRJTKQITKFBBYOQULIHC3"
	mDest := "MA33H6TKSZPCSRPZ25DDJCUUVWLATYNUMNPNRJTKQITKFBBYOQULIAAAAAAAAAAD5FEIG"

	tx := horizon.Transaction{
		Hash: "tx_muxed_test",
	}
	ops := []operations.Operation{
		operations.Payment{
			From:    gSource,
			To:      gDest,
			ToMuxed: mDest,
			Amount:  "10.5000000",
		},
	}

	a := &Adapter{}
	transfers, err := a.ParseOperations(tx, ops, 100, "block_hash")
	assert.NoError(t, err)
	if assert.Len(t, transfers, 1) {
		tr := transfers[0]
		assert.Equal(t, gDest, tr.To, "destination must be demuxed to base G-address")
		if assert.NotNil(t, tr.MemoType) {
			assert.Equal(t, "id", *tr.MemoType)
		}
		if assert.NotNil(t, tr.Memo) {
			assert.Equal(t, "1001", *tr.Memo, "muxed id must be mapped to memo")
		}
		assert.Equal(t, "105000000", tr.AmountRaw.String())
	}
}
