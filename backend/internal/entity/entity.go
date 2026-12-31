// Package entity holds domain types mirroring migrations/000001_baseline.up.sql.
// The schema is authoritative; keep these in sync with it, not the reverse.
package entity

import "time"

// internal/entity/transfer.go

type ListTransfersFilter struct {
	UserID      string
	Environment string
	WalletID    *string
	Status      *string
	Memo        *string
	Limit       int32
	Offset      int32
}

// CustomerTransfer carries transfer facts joined with human-readable chain and asset attributes.
// The JSON names are the public wire format the SDK decodes; fixtures/wire/transfer.json
// pins them in both test suites.
type CustomerTransfer struct {
	ID                 string  `json:"id"`
	Chain              string  `json:"chain"`
	MonitoredAccountID string  `json:"monitored_account_id"`
	DepositRouteID     *string `json:"deposit_route_id"`
	AssetID            string  `json:"asset_id"`
	AssetSymbol        string  `json:"asset_symbol"`
	AssetDecimals      int     `json:"asset_decimals"`
	// AssetIssuer tells apart tokens that share a symbol. nil = the chain's own coin.
	AssetIssuer *string `json:"asset_issuer"`
	// AssetVerified is false until staff approve the token. Anyone can issue a
	// token called USDC, so never credit an unverified one.
	AssetVerified bool      `json:"asset_verified"`
	TxHash        string    `json:"tx_hash"`
	EventIndex    int       `json:"event_index"`
	OuterTxHash   *string   `json:"outer_tx_hash"`
	From          string    `json:"from_address"`
	To            string    `json:"to_address"`
	MemoType      *string   `json:"memo_type"`
	Memo          *string   `json:"memo"`
	AmountRaw     string    `json:"amount_raw"` // base units as decimal string (uint256-safe)
	Status        string    `json:"status"`
	BlockHeight   *int64    `json:"block_height"`
	BlockHash     *string   `json:"block_hash"`
	Confirmations int       `json:"confirmations"`
	CreatedAt     time.Time `json:"created_at"`
}

// CustomerVolume represents trailing volume analytics for a customer per chain/asset.
type CustomerVolume struct {
	Chain        string `json:"chain"`
	Symbol       string `json:"symbol"`
	Decimals     int    `json:"decimals"`
	Transfers24h int64  `json:"transfers_24h"`
	VolumeRaw24h string `json:"volume_raw_24h"`
}

// ProofPathEntry represents one step in the Merkle proof path.
type ProofPathEntry struct {
	Hash     string `json:"hash"`
	Position string `json:"position"`
}

// TransferProof represents the response for GET /v1/transfers/:id/proof.
type TransferProof struct {
	TransferID string           `json:"transferId"`
	MerkleRoot string           `json:"merkleRoot"`
	ProofPath  []ProofPathEntry `json:"proofPath"`
	// CustomerID is the wallet the deposit was credited to when the batch
	// closed, and Salt the random value hashed with it. Both are absent on
	// proofs issued before customers were included.
	CustomerID   *string `json:"customerId,omitempty"`
	Salt         *string `json:"salt,omitempty"`
	AnchorChain  *string `json:"anchorChain,omitempty"`
	AnchorTxHash *string `json:"anchorTxHash,omitempty"`
	// AnchorContract is the Soroban proof registry holding the root.
	AnchorContract *string `json:"anchorContract,omitempty"`
}

// Transfer is one value-movement event (FR-ING-1): an ERC-20 log, a Stellar
// payment operation, a Solana instruction  never a whole transaction.
type Transfer struct {
	ID                 string
	ChainID            string
	MonitoredAccountID string  // physical fact: always set (FR-ING-2)
	DepositRouteID     *string // nil = unrouted -> reconciliation queue
	AssetID            string
	TxHash             string
	EventIndex         int
	OuterTxHash        *string // fee-bump / envelope hash (FR-ING-7)
	From, To           string
	MemoType, Memo     *string // as delivered on-chain (FR-ING-6)
	MuxedID            *string // customer ID inside a Stellar M-address
	AmountRaw          string  // base units as decimal string (uint256-safe)
	Status             string  // pending | confirmed | failed | orphaned
	BlockHeight        *int64
	BlockHash          *string
	Confirmations      int
	CreatedAt          time.Time
}

// ConflictingCustomer reports whether the payment names two customers: an
// M-address for one and a memo for another. Either could be the mistake, so it
// must be left for staff rather than credited (ADR 0007).
func (t Transfer) ConflictingCustomer() bool {
	if t.MuxedID == nil || t.Memo == nil {
		return false
	}
	return t.MemoType == nil || *t.MemoType != "id" || *t.Memo != *t.MuxedID
}

// DepositRoute is a wallet's claim on funds arriving at a monitored account.
type DepositRoute struct {
	ID                 string
	MonitoredAccountID string
	ChainID            string
	WalletID           string
	Address            string  // the monitored account's address, joined at read/create time not a deposit_routes column
	MemoType, Memo     *string // both nil = whole-account route
	Active             bool
}

// MonitoredAccount is one on-chain address the ingester scans.
type MonitoredAccount struct {
	ID      string
	ChainID string
	Address string
	Active  bool
}

// Chain is a row of the chain registry.
type Chain struct {
	ID                    string
	Name                  string
	ChainType             string
	RPCEndpoint           string
	ConfirmationsRequired int
	SupportsMemo          bool
	Active                bool
}

// WebhookEvent is one delivery attempt record (payload snapshotted at enqueue).
type WebhookEvent struct {
	ID             string
	EndpointID     string
	TransactionID  *string
	MerkleBatchID  *string
	EventType      string
	Payload        []byte
	DeliveryStatus string
	RetryCount     int
	NextRetryAt    *time.Time
}

// Asset is a chain-scoped asset row (FR-AST-1). Same symbol can exist on
// multiple chains, or multiple times on one chain with different issuers
// (chain_id, symbol, contract_or_issuer) identifies it uniquely, with
// NULLS NOT DISTINCT capping native assets (ContractOrIssuer nil) at one
// per (chain_id, symbol) (T1).
type Asset struct {
	ID               string
	ChainID          string
	Symbol           string
	ContractOrIssuer *string // nil = native asset (e.g. XLM)
	Decimals         int
	Active           bool // false = auto-provisioned, pending ops review (ING-7)
}

// Wallet is a customer's logical grouping of deposit routes (FR-ACC/FR-RTE).
type Wallet struct {
	ID          string
	UserID      string
	Environment string
	Label       *string
	CreatedAt   time.Time
}

type WebhookEndpoint struct {
	ID          string
	UserID      string
	URL         string
	Environment string
	Active      bool
}

type ReconciliationCase struct {
	ID     string
	Status string
}

type ReconciliationQueueItem struct {
	TransactionID   string
	Chain           string
	Address         string
	TxHash          string
	EventIndex      int
	MemoType        *string
	Memo            *string
	MuxedID         *string // set and different from Memo: the two disagree
	Symbol          string
	AssetDecimals   int
	AssetIssuer     *string
	AssetVerified   bool
	From            string
	AmountRaw       string
	CreatedAt       time.Time
	AgeSeconds      int
	CaseID          *string
	CaseStatus      *string
	AssignedAdminID *string
}

type ChainHealth struct {
	ChainID                string
	Name                   string
	Active                 bool
	SyncStatus             string
	LastProcessedHeight    int64
	LastProcessedBlockHash *string
	LastError              *string
	CursorAgeSeconds       int64
	PendingTransfers       int64
	UnroutedTransfers      int64
}

type WebhookEndpointHealth struct {
	EndpointID                 string
	OwnerEmail                 string
	URL                        string
	Active                     bool
	Pending, Failed, Delivered int64
	OldestPendingAt            *time.Time
	OldestPendingAgeSeconds    *int64
}
