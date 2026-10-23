package entity

import "time"

// Customer is one customer organization as staff see it (users row).
type Customer struct {
	ID        string
	Email     string
	OrgName   *string
	KYCStatus string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// CustomerDetail adds the counts staff want next to the KYC decision.
type CustomerDetail struct {
	Customer
	WalletCount int64
}
