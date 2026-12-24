package entity

import "time"

// CustomerWallet is a wallet with every deposit route it owns.
type CustomerWallet struct {
	ID            string          `json:"id"`
	Label         *string         `json:"label"`
	CreatedAt     time.Time       `json:"created_at"`
	DepositRoutes []CustomerRoute `json:"deposit_routes"`
}

type CustomerRoute struct {
	ID        string    `json:"id"`
	Chain     string    `json:"chain"`
	Address   string    `json:"address"`
	MemoType  *string   `json:"memo_type"`
	Memo      *string   `json:"memo"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

// CustomerWebhookEndpoint never carries the signing secret, which is shown
// once at creation.
type CustomerWebhookEndpoint struct {
	ID        string    `json:"id"`
	URL       string    `json:"url"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

type CustomerWebhookEvent struct {
	ID            string     `json:"id"`
	EventType     string     `json:"event_type"`
	EndpointURL   string     `json:"endpoint_url"`
	TransferID    *string    `json:"transfer_id"`
	BatchID       *string    `json:"batch_id"`
	Status        string     `json:"status"`
	RetryCount    int        `json:"retry_count"`
	NextRetryAt   *time.Time `json:"next_retry_at"`
	FailureReason *string    `json:"failure_reason"`
	CreatedAt     time.Time  `json:"created_at"`
}

// CustomerProofBatch is a batch holding at least one of the customer's
// transfers. TxCount covers every customer; TransferIDs only this one's.
type CustomerProofBatch struct {
	ID             string     `json:"id"`
	MerkleRoot     string     `json:"merkle_root"`
	Status         string     `json:"status"`
	TxCount        int        `json:"tx_count"`
	TransferIDs    []string   `json:"transfer_ids"`
	AnchorTxHash   *string    `json:"anchor_tx_hash"`
	AnchorContract *string    `json:"anchor_contract"`
	ClosedAt       *time.Time `json:"closed_at"`
	AnchoredAt     *time.Time `json:"anchored_at"`
}
