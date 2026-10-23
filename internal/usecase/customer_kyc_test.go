package usecase

import (
	"errors"
	"testing"
)

func TestParseKYCStatus_AcceptsExactlyTheVocabulary(t *testing.T) {
	for _, want := range []KYCStatus{KYCPending, KYCVerified, KYCRejected} {
		got, err := ParseKYCStatus(string(want))
		if err != nil || got != want {
			t.Fatalf("ParseKYCStatus(%q) = %q, %v", want, got, err)
		}
	}
}

func TestParseKYCStatus_RejectsEverythingElse(t *testing.T) {
	for _, raw := range []string{
		"", " ", "Verified", "PENDING", " verified", "verified ", "approved", "suspended",
		"pending,verified", "verified\n", "verified'; DROP TABLE users;--",
	} {
		got, err := ParseKYCStatus(raw)
		if !errors.Is(err, ErrInvalidKYCStatus) || got != "" {
			t.Errorf("ParseKYCStatus(%q) = %q, %v; want ErrInvalidKYCStatus", raw, got, err)
		}
	}
}

func TestKYCStatuses_IsTheThreeDocumentedValues(t *testing.T) {
	want := map[KYCStatus]bool{"pending": true, "verified": true, "rejected": true}
	if len(KYCStatuses) != len(want) {
		t.Fatalf("expected %d statuses, got %v", len(want), KYCStatuses)
	}
	for _, s := range KYCStatuses {
		if !want[s] || !s.Valid() {
			t.Errorf("unexpected or invalid status %q", s)
		}
	}
	if KYCStatus("").Valid() {
		t.Error("the empty status must not be valid")
	}
}

func TestKYCStatusList_NamesEveryStatus(t *testing.T) {
	if got := KYCStatusList(); got != "pending, verified, rejected" {
		t.Fatalf("unexpected list %q", got)
	}
}
