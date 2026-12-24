package usecase

import (
	"errors"
	"slices"
	"strings"
)

// KYCStatus is the customer KYC lifecycle (FR-TEN-1). The Go list below is
// mirrored by the users_kyc_status_check constraint; an integration test
// fails if the two ever differ, so neither side can drift silently.
type KYCStatus string

const (
	KYCPending  KYCStatus = "pending"
	KYCVerified KYCStatus = "verified"
	KYCRejected KYCStatus = "rejected"
)

// KYCStatuses is the single Go-side source of truth for the vocabulary.
var KYCStatuses = []KYCStatus{KYCPending, KYCVerified, KYCRejected}

func (s KYCStatus) Valid() bool {
	return slices.Contains(KYCStatuses, s)
}

// ParseKYCStatus is strict on purpose: exact, case-sensitive match, no
// trimming and no case folding. A client sending "Verified" has a bug, and
// silently normalising it would hide that bug.
func ParseKYCStatus(raw string) (KYCStatus, error) {
	s := KYCStatus(raw)
	if !s.Valid() {
		return "", ErrInvalidKYCStatus
	}
	return s, nil
}

// KYCStatusList renders the vocabulary for error messages ("pending, verified, rejected").
func KYCStatusList() string {
	parts := make([]string, len(KYCStatuses))
	for i, s := range KYCStatuses {
		parts[i] = string(s)
	}
	return strings.Join(parts, ", ")
}

var (
	ErrInvalidKYCStatus   = errors.New("invalid kyc status")
	ErrCustomerNotFound   = errors.New("customer not found")
	ErrKYCStatusUnchanged = errors.New("kyc status unchanged")
)

// CustomerFilter drives the admin customer list. KYCStatus nil means all.
type CustomerFilter struct {
	KYCStatus *KYCStatus
	Limit     int
	Offset    int
}
