package entity

import "testing"

func TestConflictingCustomer(t *testing.T) {
	s := func(v string) *string { return &v }
	for name, tc := range map[string]struct {
		memoType, memo, muxed *string
		want                  bool
	}{
		"no M-address":                {s("id"), s("1001"), nil, false},
		"M-address alone":             {nil, nil, s("1001"), false},
		"both name the same customer": {s("id"), s("1001"), s("1001"), false},
		"they disagree":               {s("id"), s("1002"), s("1001"), true},
		"text memo with an M-address": {s("text"), s("1001"), s("1001"), true},
	} {
		got := Transfer{MemoType: tc.memoType, Memo: tc.memo, MuxedID: tc.muxed}.ConflictingCustomer()
		if got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}
