package entity

import (
	"encoding/json"
	"time"
)

// Rows shown in the staff console. The JSON names are its wire format.

type StaffAsset struct {
	ID            string    `json:"id"`
	Chain         string    `json:"chain"`
	Symbol        string    `json:"symbol"`
	Issuer        *string   `json:"issuer"` // nil = the chain's own coin
	Decimals      int       `json:"decimals"`
	Verified      bool      `json:"verified"`
	TransferCount int64     `json:"transfer_count"`
	CreatedAt     time.Time `json:"created_at"`
}

type StaffTransfer struct {
	ID            string    `json:"id"`
	Chain         string    `json:"chain"`
	AssetSymbol   string    `json:"asset_symbol"`
	AssetDecimals int       `json:"asset_decimals"`
	AssetIssuer   *string   `json:"asset_issuer"`
	AssetVerified bool      `json:"asset_verified"`
	TxHash        string    `json:"tx_hash"`
	From          string    `json:"from_address"`
	To            string    `json:"to_address"`
	MemoType      *string   `json:"memo_type"`
	Memo          *string   `json:"memo"`
	AmountRaw     string    `json:"amount_raw"`
	Status        string    `json:"status"`
	BlockHeight   *int64    `json:"block_height"`
	CreatedAt     time.Time `json:"created_at"`
	Routed        bool      `json:"routed"`
	CustomerID    *string   `json:"customer_id"`
	CustomerEmail *string   `json:"customer_email"`
	WalletLabel   *string   `json:"wallet_label"`
}

type StaffRoute struct {
	ID            string  `json:"id"`
	Memo          *string `json:"memo"`
	Active        bool    `json:"active"`
	WalletID      string  `json:"wallet_id"`
	WalletLabel   *string `json:"wallet_label"`
	CustomerEmail string  `json:"customer_email"`
}

type StaffAuditEntry struct {
	ID         string          `json:"id"`
	Action     string          `json:"action"`
	EntityType *string         `json:"entity_type"`
	EntityID   *string         `json:"entity_id"`
	Detail     json.RawMessage `json:"detail"`
	AdminEmail string          `json:"admin_email"`
	CreatedAt  time.Time       `json:"created_at"`
}

type StaffMember struct {
	ID          string     `json:"id"`
	Email       string     `json:"email"`
	DisplayName *string    `json:"display_name"`
	Role        string     `json:"role"`
	Active      bool       `json:"active"`
	LastLoginAt *time.Time `json:"last_login_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

type StaffAddress struct {
	ID         string    `json:"id"`
	ChainID    string    `json:"chain_id"`
	Chain      string    `json:"chain"`
	Address    string    `json:"address"`
	Active     bool      `json:"active"`
	RouteCount int64     `json:"route_count"`
	CreatedAt  time.Time `json:"created_at"`
}

// StaffAPIKey never carries the key itself: only its hash is stored.
type StaffAPIKey struct {
	ID          string    `json:"id"`
	Environment string    `json:"environment"`
	Active      bool      `json:"active"`
	CreatedAt   time.Time `json:"created_at"`
}
