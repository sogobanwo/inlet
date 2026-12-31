package usecase

import (
	"context"
	"time"

	"github.com/jes-labs/inlet/internal/entity"
)

// AdminIdentity is the resolved actor behind a validated admin session.
type AdminIdentity struct {
	AdminUserID string
	Role        string
}

// AdminMutationMeta carries the actor/request context an audit row needs
// supplied by the HTTP layer from AdminSessionAuth's context, never
// invented by usecase/repo.
type AdminMutationMeta struct {
	AdminUserID string
	IPAddress   string
}

type AdminCredentialStore interface {
	// found=false means no such email; distinct from active=false (an
	// existing but deactivated admin) so Login can respond identically to
	// both without leaking which case applies.
	AdminCredentials(ctx context.Context, email string) (adminUserID string, passwordHash *string, active, found bool, err error)
}

type AdminSessionStore interface {
	StartAdminCode(ctx context.Context, adminUserID string, code NewCode, mail Email) error
	// ConfirmAdminCode uses a code up and says whose it was.
	ConfirmAdminCode(ctx context.Context, tokenHash, codeHash string) (adminUserID string, err error)
	CreateAdminSession(ctx context.Context, adminUserID, tokenHash string, expiresAt time.Time) error
	TouchAdminLastLogin(ctx context.Context, adminUserID string) error
	// ValidateAdminSession returns (nil, nil) for missing/expired/inactive
	// not found is not an error.
	ValidateAdminSession(ctx context.Context, tokenHash string) (*AdminIdentity, error)
}

// AdminMutationTx is one atomic admin write: the mutation and its
// admin_audit_log row, committed together (FR-AUD-2). Replaces the old
// AdminAudit HTTP middleware, which wrapped a handler AFTER that handler's
// own transaction had already committed  structurally unable to be atomic
// with the mutation it audited.
type AdminMutationTx interface {
	// CreateOwnerLink stores an invite for the owner of a customer's account and
	// returns the email it is for.
	CreateOwnerLink(ctx context.Context, meta AdminMutationMeta, customerID, tokenHash string, expiresAt time.Time, mail func(email string) Email) (email string, err error)
	CreateMonitoredAccount(ctx context.Context, meta AdminMutationMeta, chainID, address string) (accountID string, err error)
	DeactivateMonitoredAccount(ctx context.Context, meta AdminMutationMeta, accountID string) error
	// CreateAPIKey mints a key (32 random bytes, inlet_sandbox_/inlet_live_
	// prefix), storing only its SHA-256 hash. rawKey is returned exactly
	// once here — nothing else in this codebase ever reconstructs or
	// re-displays it (FR-TEN-2).
	CreateAPIKey(ctx context.Context, meta AdminMutationMeta, userID, environment string) (rawKey, keyID string, err error)
	DeactivateAPIKey(ctx context.Context, meta AdminMutationMeta, keyID string) error
	// CreateStaff mints a new admin_users row, superadmin-only (enforced at
	// the HTTP layer, not here — this method trusts its caller). Password
	// is server-generated and returned exactly once, matching every other
	// secret this system issues.
	CreateStaff(ctx context.Context, meta AdminMutationMeta, email, displayName string, role AdminRole) (staffID, rawPassword string, err error)
	DeactivateStaff(ctx context.Context, meta AdminMutationMeta, staffID string) error
	Commit() error
	Rollback() error
	// OpenReconciliationCase starts working an unrouted transfer (T14).
	// Rejects a transfer that's already routed (nonsensical to reconcile)
	// or already has a case (reconciliation_cases.transaction_id is UNIQUE
	// — T17c).
	OpenReconciliationCase(ctx context.Context, meta AdminMutationMeta, transactionID string) (caseID string, err error)
	// AssignReconciliationCase sets the working admin; open -> investigating.
	AssignReconciliationCase(ctx context.Context, meta AdminMutationMeta, caseID, assigneeAdminID string) error
	// ResolveReconciliationCaseByRouting is the T14b path: atomically sets
	// transactions.deposit_route_id and closes the case, resolver+timestamp
	// required (DB-enforced, T17).
	ResolveReconciliationCaseByRouting(ctx context.Context, meta AdminMutationMeta, caseID, depositRouteID string) error
	// WriteOffReconciliationCase closes a case with a note; the transfer's
	// deposit_route_id is NEVER touched — it stays unrouted, permanently
	// provable via the case's own resolution_note + resolver + timestamp.
	WriteOffReconciliationCase(ctx context.Context, meta AdminMutationMeta, caseID, note string) error
	// HaltChain stops ingestion at the next block boundary (the runner reads
	// sync_status before each block). The reason is stored in last_error so
	// the dashboard shows why, and is audited with a before/after diff.
	HaltChain(ctx context.Context, meta AdminMutationMeta, chainID, reason string) error
	// ResumeChain clears the halt; the ingester restarts from the cursor.
	ResumeChain(ctx context.Context, meta AdminMutationMeta, chainID string) error
	// SetAssetApproval decides whether a token counts as money. Approving it
	// sends the webhooks held back while it was unverified.
	SetAssetApproval(ctx context.Context, meta AdminMutationMeta, assetID string, approved bool) error
	// CreateCustomer adds an account that API keys can then be issued to.
	CreateCustomer(ctx context.Context, meta AdminMutationMeta, email, orgName string) (customerID string, err error)

	// SetCustomerKYCStatus moves a customer's kyc_status within the CHECK
	// vocabulary (FR-TEN-3), audited with a before/after diff. A no-op change
	// returns ErrKYCStatusUnchanged and writes nothing.
	SetCustomerKYCStatus(ctx context.Context, meta AdminMutationMeta, customerID string, status KYCStatus, note string) error
}

type AdminMutationTxBeginner interface {
	BeginAdminMutationTx(ctx context.Context) (AdminMutationTx, error)
}

// RouteReader supplies candidate routes for an account. This is the
// reference implementation and contract-test target (Ingest.ResolveRoute).
// The ingest hot path resolves routes transactionally instead, via
// BlockTx.ResolveRoute (see interfaces.go / repo.postgresBlockTx)  a
// single query run inside the block's own transaction (FR-ING-9), not
// through this interface.
type RouteReader interface {
	RoutesForAccount(ctx context.Context, accountID string) ([]entity.DepositRoute, error)
}

// TransferWriter persists transfers idempotently (FR-ING-1).
type TransferWriter interface {
	InsertTransfer(ctx context.Context, t entity.Transfer) (inserted bool, err error)
}

// BlockTx is one atomic unit of work for ING-4 / FR-ING-9: N route-resolve +
// insert pairs, then a single cursor advance, all committed or rolled back
// together. A BlockTx must be committed or rolled back exactly once.
type BlockTx interface {
	// ResolveRoute returns (nil, nil) when no route matches  that is a
	// valid, expected outcome (FR-ING-2), not an error. A non-nil error means
	// the resolution itself failed and the caller should abort the block.
	ResolveRoute(ctx context.Context, accountID string, memoType, memo *string) (*string, error)
	InsertTransfer(ctx context.Context, t entity.Transfer) (inserted bool, err error)
	AdvanceCursor(ctx context.Context, chainID string, height int64, blockHash string) error
	Commit() error
	Rollback() error
}

// BlockTxBeginner starts a BlockTx. Implemented by repo.Postgres.
type BlockTxBeginner interface {
	BeginBlockTx(ctx context.Context) (BlockTx, error)
}

// ChainTipReader supplies the confirmation poller's tip proxy
// chain_sync_status.last_processed_height, deliberately NOT a live RPC
// call. This keeps confirmation counting coherent with what the ingester
// has actually scanned: a transfer can never be reported more-confirmed
// than the ingester's own view of the chain.
type ChainTipReader interface {
	TipHeight(ctx context.Context, chainID string) (int64, error)
}

// ConfirmationTx is one atomic confirmation-poll tick for a single chain:
// recompute confirmations against tip, flip newly-final rows to
// 'confirmed', and enqueue exactly one tx.confirmed webhook per active
// endpoint owned by each just-confirmed, ROUTED transfer's wallet  all in
// one DB transaction (mirrors BlockTx's atomicity pattern, IMPLEMENTATION.md
// §4.2).
//
// Unrouted transfers that become confirmed still flip status (recorded per
// FR-ING-2's record-first philosophy) but do NOT enqueue a webhook  there
// is no wallet to notify. Late routing (T14b) does not retroactively fire a
// catch-up tx.confirmed.
type ConfirmationTx interface {
	PollChain(ctx context.Context, chainID string, tip int64, confirmationsRequired int) (justConfirmedIDs []string, err error)
	Commit() error
	Rollback() error
}

type ConfirmationTxBeginner interface {
	BeginConfirmationTx(ctx context.Context) (ConfirmationTx, error)
}

// AssetResolver resolves an incoming (chain, symbol, contract_or_issuer) to
// a real assets row, auto-provisioning it as active=false  "record-and-
// flag"  when unseen (ING-7 / FR-AST-1). decimals is supplied by the
// caller (the chain adapter, which knows its own chain's convention  7 is
// a Stellar protocol constant, not universal) and is never touched on an
// existing row: see ResolveOrCreateAsset's SQL comment for why a race must
// not downgrade an already-verified asset.
type AssetResolver interface {
	ResolveAsset(ctx context.Context, chainID, symbol string, contractOrIssuer *string, decimals int) (assetID string, err error)
}

// MonitoredAccountResolver looks up whether an address is actively
// monitored on a chain. Queried fresh per call, never cached  a newly
// added account (ING-8) must be picked up without an ingester restart.
// nil, nil means the address isn't monitored: skip the transfer silently,
// most on-chain activity isn't ours (ING-5).
type MonitoredAccountResolver interface {
	MonitoredAccountID(ctx context.Context, chainID, address string) (*string, error)
}

// AdminReader covers read-only admin views — kept separate from
// AdminMutationTx deliberately: a view endpoint has no audit obligation
// (nothing changes), so it shouldn't share an interface with methods that
// do.
type AdminReader interface {
	ListReconciliationQueue(ctx context.Context) ([]entity.ReconciliationQueueItem, error)
	ListChainHealth(ctx context.Context) ([]entity.ChainHealth, error)
	ListWebhookHealth(ctx context.Context) ([]entity.WebhookEndpointHealth, error)

	ListCustomers(ctx context.Context, f CustomerFilter) ([]entity.Customer, error)
	GetCustomer(ctx context.Context, customerID string) (*entity.CustomerDetail, error)
}

// MerkleMember represents a transfer that is a member of a Merkle batch.
type MerkleMember struct {
	ID          string
	ChainID     string
	ChainName   string
	TxHash      string
	EventIndex  int
	FromAddress string
	ToAddress   string
	AmountRaw   string
	AssetID     string
	CustomerID  string // the wallet credited
}

// MerkleProof is what is stored so a member can be proven later.
type MerkleProof struct {
	Path       []byte // JSON
	CustomerID string
	Salt       string
}

// MerkleBatchTx provides atomic operations for Merkle batching:
// assigning transfers to batches, closing batches, writing proofs, and anchoring.
type MerkleBatchTx interface {
	GetOrCreateOpenBatch(ctx context.Context) (batchID string, txCount int, err error)
	AssignCandidatesToBatch(ctx context.Context, batchID string, txIDs []string) error
	GetBatchMembers(ctx context.Context, batchID string) ([]MerkleMember, error)
	CloseBatch(ctx context.Context, batchID string, root string, proofs map[string]MerkleProof) error
	AnchorBatch(ctx context.Context, batchID string, anchorChainID string, receipt AnchorReceipt) error
	EnqueueBatchSettledWebhooks(ctx context.Context, batchID string) error
	Commit() error
	Rollback() error
}

// ClosedBatch is a batch with a root that is not anchored yet.
type ClosedBatch struct {
	ID      string
	Root    string
	TxCount int
}

// ClosedBatchReader lists batches waiting to be anchored, oldest first.
type ClosedBatchReader interface {
	ClosedBatches(ctx context.Context) ([]ClosedBatch, error)
}

// MerkleBatchTxBeginner begins a MerkleBatchTx.
type MerkleBatchTxBeginner interface {
	BeginMerkleBatchTx(ctx context.Context) (MerkleBatchTx, error)
}

// MerkleProofReader retrieves proof and batch info for a transfer.
type MerkleProofReader interface {
	GetTransferProof(ctx context.Context, transferID, userID, environment string) (*entity.TransferProof, error)
}
