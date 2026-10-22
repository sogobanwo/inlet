package stellar

import "testing"

func TestCursorForHeight(t *testing.T) {
	cases := []struct {
		from int64
		want string
	}{
		{0, ""},
		{1, ""},
		{2, "4294967296"},     // cursor = ledger 1's token -> first record is ledger 2
		{3, "8589934592"},     // ledger 2's token
		{131, "558345748480"}, // 130 << 32
	}
	for _, tc := range cases {
		if got := cursorForHeight(tc.from); got != tc.want {
			t.Fatalf("cursorForHeight(%d) = %q, want %q", tc.from, got, tc.want)
		}
	}
}
