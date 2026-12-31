package http

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/usecase"
)

type adminAuther interface {
	Login(ctx context.Context, email, password string) (codeToken string, err error)
	ConfirmLogin(ctx context.Context, codeToken, code string) (sessionToken string, err error)
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginCodeResponse struct {
	CodeToken string `json:"code_token"`
}

type loginCodeRequest struct {
	Token string `json:"token"`
	Code  string `json:"code"`
}

type loginResponse struct {
	Token string `json:"token"`
}

type createAPIKeyRequest struct {
	UserID      string `json:"user_id"`
	Environment string `json:"environment"`
}

type apiKeyResponse struct {
	ID  string `json:"id"`
	Key string `json:"key"` // raw key shown exactly once, never again, never logged
}

// @Summary      Create an API key
// @Description  Issues a new customer API key. The raw key is shown exactly once and never logged.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        request body createAPIKeyRequest true "User ID and environment (sandbox|production)"
// @Success      201 {object} apiKeyResponse
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/api-keys [post]
func (h *AdminHandlers) createAPIKey(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	var req createAPIKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.UserID == "" || (req.Environment != "sandbox" && req.Environment != "production") {
		respond(c, http.StatusBadRequest, errorResponse{Error: "user_id and a valid environment (sandbox|production) are required"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	rawKey, id, err := tx.CreateAPIKey(c.Request.Context(), meta, req.UserID, req.Environment)
	if err != nil {
		switch {
		case errors.Is(err, usecase.ErrInvalidEnvironment):
			respond(c, http.StatusBadRequest, errorResponse{Error: "environment must be sandbox or production"})
		case errors.Is(err, usecase.ErrUserNotFound):
			respond(c, http.StatusNotFound, errorResponse{Error: "user not found"})
		default:
			respond(c, http.StatusInternalServerError, errorResponse{Error: "create api key failed"})
		}
		return
	}
	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}

	respond(c, http.StatusCreated, apiKeyResponse{ID: id, Key: rawKey})
}

// @Summary      Deactivate an API key
// @Description  Deactivates a customer API key
// @Tags         admin
// @Param        id path string true "API Key ID"
// @Success      204 "No Content"
// @Failure      401 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/api-keys/{id} [delete]
func (h *AdminHandlers) deactivateAPIKey(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	id := c.Param("id")
	if id == "" {
		respond(c, http.StatusBadRequest, errorResponse{Error: "missing id"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	if err := tx.DeactivateAPIKey(c.Request.Context(), meta, id); err != nil {
		if errors.Is(err, usecase.ErrNotFound) {
			respond(c, http.StatusNotFound, errorResponse{Error: "api key not found"})
			return
		}
		respond(c, http.StatusInternalServerError, errorResponse{Error: "deactivate failed"})
		return
	}
	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}
	c.Status(http.StatusNoContent)
	c.Writer.WriteHeaderNow()
}

// @Summary      Admin login
// @Description  Checks an admin user's password and emails them a code. Public, no auth required.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        request body loginRequest true "Admin credentials"
// @Success      202 {object} loginCodeResponse
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Router       /admin/login [post]
func (h *AdminHandlers) login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}

	token, err := h.Auth.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, usecase.ErrInvalidCredentials) {
			respond(c, http.StatusUnauthorized, errorResponse{Error: "invalid email or password"})
			return
		}
		if errors.Is(err, usecase.ErrTooManyCodes) {
			respond(c, http.StatusTooManyRequests, errorResponse{Error: "too many codes, try again in an hour"})
			return
		}
		respond(c, http.StatusInternalServerError, errorResponse{Error: "login failed"})
		return
	}

	respond(c, http.StatusAccepted, loginCodeResponse{CodeToken: token})
}

// @Summary      Confirm an admin login
// @Description  Exchanges the emailed code for a session token. Public, no auth required.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        request body loginCodeRequest true "Emailed code"
// @Success      200 {object} loginResponse
// @Failure      400 {object} errorResponse
// @Failure      410 {object} errorResponse
// @Router       /admin/login/code [post]
func (h *AdminHandlers) loginCode(c *gin.Context) {
	var req loginCodeRequest
	if !readBody(c, &req) {
		return
	}
	token, err := h.Auth.ConfirmLogin(c.Request.Context(), req.Token, req.Code)
	switch {
	case errors.Is(err, usecase.ErrWrongCode):
		respond(c, http.StatusBadRequest, errorResponse{Error: "wrong code"})
	case errors.Is(err, usecase.ErrCodeEnded):
		respond(c, http.StatusGone, errorResponse{Error: "code expired or tried too often"})
	case err != nil:
		_ = c.Error(err)
		respond(c, http.StatusInternalServerError, errorResponse{Error: "login failed"})
	default:
		respond(c, http.StatusOK, loginResponse{Token: token})
	}
}

type createMonitoredAccountRequest struct {
	ChainID string `json:"chain_id"`
	Address string `json:"address"`
}

type monitoredAccountResponse struct {
	ID string `json:"id"`
}

// createMonitoredAccount: POST /admin/monitored-accounts (ING-8 / FR-ACC-1).
//
// @Summary      Create a monitored account
// @Description  Registers a chain address for monitoring
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        request body createMonitoredAccountRequest true "Chain + address"
// @Success      201 {object} monitoredAccountResponse
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      409 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/monitored-accounts [post]
func (h *AdminHandlers) createMonitoredAccount(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}

	var req createMonitoredAccountRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.ChainID == "" || req.Address == "" {
		respond(c, http.StatusBadRequest, errorResponse{Error: "chain_id and address are required"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	id, err := tx.CreateMonitoredAccount(c.Request.Context(), meta, req.ChainID, req.Address)
	if err != nil {
		if errors.Is(err, usecase.ErrDuplicateAddress) {
			respond(c, http.StatusConflict, errorResponse{Error: "address already monitored on this chain"})
			return
		}
		respond(c, http.StatusInternalServerError, errorResponse{Error: "create failed"})
		return
	}

	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}

	respond(c, http.StatusCreated, monitoredAccountResponse{ID: id})
}

// deactivateMonitoredAccount: DELETE /admin/monitored-accounts/:id never
// hard-delete, matching this schema's RESTRICT convention elsewhere.
//
// deactivateMonitoredAccount: DELETE /admin/monitored-accounts/:id ...
//
// @Summary      Deactivate a monitored account
// @Description  Deactivates (never hard-deletes) a monitored account
// @Tags         admin
// @Param        id path string true "Monitored Account ID"
// @Success      204 "No Content"
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/monitored-accounts/{id} [delete]
func (h *AdminHandlers) deactivateMonitoredAccount(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}

	id := c.Param("id")
	if id == "" {
		respond(c, http.StatusBadRequest, errorResponse{Error: "missing id"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	if err := tx.DeactivateMonitoredAccount(c.Request.Context(), meta, id); err != nil {
		if errors.Is(err, usecase.ErrNotFound) {
			respond(c, http.StatusNotFound, errorResponse{Error: "monitored account not found"})
			return
		}
		respond(c, http.StatusInternalServerError, errorResponse{Error: "deactivate failed"})
		return
	}

	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}
	c.Status(http.StatusNoContent)
	c.Writer.WriteHeaderNow()
}

type createStaffRequest struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name,omitempty"`
	Role        string `json:"role"`
}

type staffResponse struct {
	ID       string `json:"id"`
	Password string `json:"password"` // shown once, never again
}

// @Summary      Create a staff account
// @Description  Superadmin-only. Creates a new admin_users row with a server-generated password, shown exactly once and never logged.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        request body createStaffRequest true "Email, display name, and role (superadmin|ops|support|read_only)"
// @Success      201 {object} staffResponse
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      403 {object} errorResponse
// @Failure      409 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/staff [post]
func (h *AdminHandlers) createStaff(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	var req createStaffRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	role := usecase.AdminRole(req.Role)
	switch role {
	case usecase.RoleSuperadmin, usecase.RoleOps, usecase.RoleSupport, usecase.RoleReadOnly:
	default:
		respond(c, http.StatusBadRequest, errorResponse{Error: "role must be one of superadmin, ops, support, read_only"})
		return
	}
	if req.Email == "" {
		respond(c, http.StatusBadRequest, errorResponse{Error: "email is required"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	id, rawPassword, err := tx.CreateStaff(c.Request.Context(), meta, req.Email, req.DisplayName, role)
	if err != nil {
		if errors.Is(err, usecase.ErrDuplicateEmail) {
			respond(c, http.StatusConflict, errorResponse{Error: "email already in use"})
			return
		}
		respond(c, http.StatusInternalServerError, errorResponse{Error: "create staff failed"})
		return
	}
	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}

	respond(c, http.StatusCreated, staffResponse{ID: id, Password: rawPassword})
}

// @Summary      Deactivate a staff account
// @Description  Superadmin-only. Deactivates (never hard-deletes) an admin_users row — off-boarding path (ADM-1, mirrors T18).
// @Tags         admin
// @Produce      json
// @Param        id path string true "Staff (admin_users) ID"
// @Success      204
// @Failure      401 {object} errorResponse
// @Failure      403 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/staff/{id} [delete]
func (h *AdminHandlers) deactivateStaff(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	id := c.Param("id")

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	if err := tx.DeactivateStaff(c.Request.Context(), meta, id); err != nil {
		if errors.Is(err, usecase.ErrNotFound) {
			respond(c, http.StatusNotFound, errorResponse{Error: "staff member not found"})
			return
		}
		respond(c, http.StatusInternalServerError, errorResponse{Error: "deactivate failed"})
		return
	}
	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}
	c.Status(http.StatusNoContent)
	c.Writer.WriteHeaderNow()
}

type openReconciliationCaseRequest struct {
	TransactionID string `json:"transaction_id"`
}

type reconciliationCaseResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// @Summary      Open a reconciliation case
// @Description  Ops/superadmin. Starts working an unrouted transfer (T14). Rejects an already-routed transfer or a duplicate case (T17c).
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        request body openReconciliationCaseRequest true "Transaction ID"
// @Success      201 {object} reconciliationCaseResponse
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      403 {object} errorResponse
// @Failure      409 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/reconciliation-cases [post]
func (h *AdminHandlers) openReconciliationCase(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	var req openReconciliationCaseRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.TransactionID == "" {
		respond(c, http.StatusBadRequest, errorResponse{Error: "transaction_id is required"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	caseID, err := tx.OpenReconciliationCase(c.Request.Context(), meta, req.TransactionID)
	if err != nil {
		switch {
		case errors.Is(err, usecase.ErrDuplicateCase):
			respond(c, http.StatusConflict, errorResponse{Error: "a case already exists for this transfer"})
		case errors.Is(err, usecase.ErrTransferAlreadyRouted):
			respond(c, http.StatusConflict, errorResponse{Error: "transfer is already routed"})
		default:
			respond(c, http.StatusInternalServerError, errorResponse{Error: "open case failed"})
		}
		return
	}
	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}
	respond(c, http.StatusCreated, reconciliationCaseResponse{ID: caseID, Status: "open"})
}

type assignReconciliationCaseRequest struct {
	AssigneeAdminID string `json:"assignee_admin_id"`
}

// @Summary      Assign a reconciliation case
// @Description  Ops/superadmin. Assigns a case to a staff member; open -> investigating.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        id path string true "Case ID"
// @Param        request body assignReconciliationCaseRequest true "Assignee admin ID"
// @Success      204
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      403 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      409 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/reconciliation-cases/{id}/assign [post]
func (h *AdminHandlers) assignReconciliationCase(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	var req assignReconciliationCaseRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.AssigneeAdminID == "" {
		respond(c, http.StatusBadRequest, errorResponse{Error: "assignee_admin_id is required"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	if err := tx.AssignReconciliationCase(c.Request.Context(), meta, c.Param("id"), req.AssigneeAdminID); err != nil {
		switch {
		case errors.Is(err, usecase.ErrCaseNotFound):
			respond(c, http.StatusNotFound, errorResponse{Error: "case not found"})
		case errors.Is(err, usecase.ErrCaseAlreadyTerminal):
			respond(c, http.StatusConflict, errorResponse{Error: "case already resolved or written off"})
		default:
			respond(c, http.StatusInternalServerError, errorResponse{Error: "assign failed"})
		}
		return
	}
	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}
	c.Status(http.StatusNoContent)
	c.Writer.WriteHeaderNow()
}

type resolveReconciliationCaseRequest struct {
	DepositRouteID string `json:"deposit_route_id"`
}

// @Summary      Resolve a reconciliation case by routing (T14b)
// @Description  Ops/superadmin. Atomically sets the transfer's deposit_route_id and closes the case with resolver+timestamp.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        id path string true "Case ID"
// @Param        request body resolveReconciliationCaseRequest true "Deposit route to attach"
// @Success      204
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      403 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      409 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/reconciliation-cases/{id}/resolve [post]
func (h *AdminHandlers) resolveReconciliationCase(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	var req resolveReconciliationCaseRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.DepositRouteID == "" {
		respond(c, http.StatusBadRequest, errorResponse{Error: "deposit_route_id is required"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	if err := tx.ResolveReconciliationCaseByRouting(c.Request.Context(), meta, c.Param("id"), req.DepositRouteID); err != nil {
		switch {
		case errors.Is(err, usecase.ErrCaseNotFound):
			respond(c, http.StatusNotFound, errorResponse{Error: "case not found"})
		case errors.Is(err, usecase.ErrCaseAlreadyTerminal):
			respond(c, http.StatusConflict, errorResponse{Error: "case already resolved or written off"})
		case errors.Is(err, usecase.ErrTransferAlreadyRouted):
			respond(c, http.StatusConflict, errorResponse{Error: "transfer is already routed"})
		case errors.Is(err, usecase.ErrInvalidDepositRoute):
			respond(c, http.StatusBadRequest, errorResponse{Error: "deposit route does not belong to this transfer's account"})
		default:
			respond(c, http.StatusInternalServerError, errorResponse{Error: "resolve failed"})
		}
		return
	}
	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}
	c.Status(http.StatusNoContent)
	c.Writer.WriteHeaderNow()
}

type writeOffReconciliationCaseRequest struct {
	Note string `json:"note"`
}

// @Summary      Write off a reconciliation case
// @Description  Ops/superadmin. Closes a case with a note; the transfer's deposit_route_id is NEVER touched — it stays unrouted, permanently provable.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        id path string true "Case ID"
// @Param        request body writeOffReconciliationCaseRequest true "Resolution note"
// @Success      204
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      403 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      409 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/reconciliation-cases/{id}/write-off [post]
func (h *AdminHandlers) writeOffReconciliationCase(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	var req writeOffReconciliationCaseRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	if err := tx.WriteOffReconciliationCase(c.Request.Context(), meta, c.Param("id"), req.Note); err != nil {
		switch {
		case errors.Is(err, usecase.ErrWriteOffNoteRequired):
			respond(c, http.StatusBadRequest, errorResponse{Error: "a resolution note is required"})
		case errors.Is(err, usecase.ErrCaseNotFound):
			respond(c, http.StatusNotFound, errorResponse{Error: "case not found"})
		case errors.Is(err, usecase.ErrCaseAlreadyTerminal):
			respond(c, http.StatusConflict, errorResponse{Error: "case already resolved or written off"})
		default:
			respond(c, http.StatusInternalServerError, errorResponse{Error: "write-off failed"})
		}
		return
	}
	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}
	c.Status(http.StatusNoContent)
	c.Writer.WriteHeaderNow()
}

type AdminHandlers struct {
	Auth    adminAuther
	Tx      usecase.AdminMutationTxBeginner
	Reader  usecase.AdminReader
	Console StaffConsole
	Emails  usecase.Emails
}

type reconciliationQueueItemResponse struct {
	TransactionID string  `json:"transaction_id"`
	Chain         string  `json:"chain"`
	Address       string  `json:"address"`
	TxHash        string  `json:"tx_hash"`
	EventIndex    int     `json:"event_index"`
	MemoType      *string `json:"memo_type,omitempty"`
	Memo          *string `json:"memo,omitempty"`
	// MuxedID is the customer ID inside a Stellar M-address. If it differs from
	// the memo, the payment names two customers.
	MuxedID         *string `json:"muxed_id,omitempty"`
	Symbol          string  `json:"symbol"`
	AssetDecimals   int     `json:"asset_decimals"`
	AssetIssuer     *string `json:"asset_issuer"`
	AssetVerified   bool    `json:"asset_verified"`
	From            string  `json:"from_address"`
	AmountRaw       string  `json:"amount_raw"`
	CreatedAt       string  `json:"created_at"`
	AgeSeconds      int     `json:"age_seconds"` // ASSUMPTION: verify unit against the view's real SQL
	CaseID          *string `json:"case_id,omitempty"`
	CaseStatus      *string `json:"case_status,omitempty"`
	AssignedAdminID *string `json:"assigned_admin_id,omitempty"`
}

// @Summary      List the reconciliation queue
// @Description  All four admin roles (view-only). Backed by admin_v_reconciliation_queue (T14/T20).
// @Tags         admin
// @Produce      json
// @Success      200 {array} reconciliationQueueItemResponse
// @Failure      401 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/reconciliation-queue [get]
func (h *AdminHandlers) listReconciliationQueue(c *gin.Context) {
	if _, ok := AdminIdentityFromContext(c.Request.Context()); !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	items, err := h.Reader.ListReconciliationQueue(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "list reconciliation queue failed"})
		return
	}
	resp := make([]reconciliationQueueItemResponse, len(items))
	for i, it := range items {
		resp[i] = reconciliationQueueItemResponse{
			TransactionID: it.TransactionID, Chain: it.Chain, Address: it.Address, TxHash: it.TxHash,
			EventIndex: it.EventIndex, MemoType: it.MemoType, Memo: it.Memo, MuxedID: it.MuxedID, Symbol: it.Symbol,
			AssetDecimals: it.AssetDecimals, AssetIssuer: it.AssetIssuer, AssetVerified: it.AssetVerified, From: it.From,
			AmountRaw: it.AmountRaw, CreatedAt: it.CreatedAt.Format(time.RFC3339), AgeSeconds: it.AgeSeconds,
			CaseID: it.CaseID, CaseStatus: it.CaseStatus, AssignedAdminID: it.AssignedAdminID,
		}
	}
	respond(c, http.StatusOK, resp)
}

type haltChainRequest struct {
	Reason string `json:"reason"`
}

// @Summary      Halt a chain's ingestion
// @Description  Ops/superadmin. The ingester stops at the next block boundary. A reason is required and is shown on the chain health dashboard.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        id path string true "Chain ID"
// @Param        request body haltChainRequest true "Reason for the halt"
// @Success      204
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      403 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      409 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/chains/{id}/halt [post]
func (h *AdminHandlers) haltChain(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	var req haltChainRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	if err := tx.HaltChain(c.Request.Context(), meta, c.Param("id"), req.Reason); err != nil {
		switch {
		case errors.Is(err, usecase.ErrHaltReasonRequired):
			respond(c, http.StatusBadRequest, errorResponse{Error: "a reason is required"})
		case errors.Is(err, usecase.ErrChainNotFound):
			respond(c, http.StatusNotFound, errorResponse{Error: "chain not found"})
		case errors.Is(err, usecase.ErrChainAlreadyHalted):
			respond(c, http.StatusConflict, errorResponse{Error: "chain is already halted"})
		default:
			respond(c, http.StatusInternalServerError, errorResponse{Error: "halt failed"})
		}
		return
	}
	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}
	c.Status(http.StatusNoContent)
	c.Writer.WriteHeaderNow()
}

// @Summary      Resume a halted chain
// @Description  Ops/superadmin. Clears the halt; the ingester restarts from its persisted cursor.
// @Tags         admin
// @Produce      json
// @Param        id path string true "Chain ID"
// @Success      204
// @Failure      401 {object} errorResponse
// @Failure      403 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      409 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/chains/{id}/resume [post]
func (h *AdminHandlers) resumeChain(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	if err := tx.ResumeChain(c.Request.Context(), meta, c.Param("id")); err != nil {
		switch {
		case errors.Is(err, usecase.ErrChainNotFound):
			respond(c, http.StatusNotFound, errorResponse{Error: "chain not found"})
		case errors.Is(err, usecase.ErrChainNotHalted):
			respond(c, http.StatusConflict, errorResponse{Error: "chain is not halted"})
		default:
			respond(c, http.StatusInternalServerError, errorResponse{Error: "resume failed"})
		}
		return
	}
	if err := tx.Commit(); err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}
	c.Status(http.StatusNoContent)
	c.Writer.WriteHeaderNow()
}

type chainHealthResponse struct {
	ChainID                string  `json:"chain_id"`
	Name                   string  `json:"name"`
	Active                 bool    `json:"active"`
	SyncStatus             string  `json:"sync_status"`
	LastProcessedHeight    int64   `json:"last_processed_height"`
	LastProcessedBlockHash *string `json:"last_processed_block_hash,omitempty"`
	CursorAgeSeconds       int64   `json:"cursor_age_seconds"`
	PendingTransfers       int64   `json:"pending_transfers"`
	UnroutedTransfers      int64   `json:"unrouted_transfers"`
	LastError              *string `json:"last_error,omitempty"`
}

// @Summary      Chain health
// @Description  All four admin roles (view-only). Cursor position and age (seconds since a block last committed), backlog counts, and last_error per chain (T20b).
// @Tags         admin
// @Produce      json
// @Success      200 {array} chainHealthResponse
// @Failure      401 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/chain-health [get]
func (h *AdminHandlers) listChainHealth(c *gin.Context) {
	if _, ok := AdminIdentityFromContext(c.Request.Context()); !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	items, err := h.Reader.ListChainHealth(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "list chain health failed"})
		return
	}
	resp := make([]chainHealthResponse, len(items))
	for i, it := range items {
		resp[i] = chainHealthResponse{
			ChainID: it.ChainID, Name: it.Name, Active: it.Active, SyncStatus: it.SyncStatus,
			LastProcessedHeight: it.LastProcessedHeight, LastProcessedBlockHash: it.LastProcessedBlockHash,
			CursorAgeSeconds: it.CursorAgeSeconds, PendingTransfers: it.PendingTransfers,
			UnroutedTransfers: it.UnroutedTransfers, LastError: it.LastError,
		}
	}
	respond(c, http.StatusOK, resp)
}

type webhookHealthResponse struct {
	EndpointID              string  `json:"endpoint_id"`
	OwnerEmail              string  `json:"owner_email"`
	URL                     string  `json:"url"`
	Active                  bool    `json:"active"`
	Pending                 int64   `json:"pending"`
	Failed                  int64   `json:"failed"`
	Delivered               int64   `json:"delivered"`
	OldestPendingAt         *string `json:"oldest_pending_at,omitempty"`
	OldestPendingAgeSeconds *int64  `json:"oldest_pending_age_seconds,omitempty"`
}

// @Summary      Webhook delivery health
// @Description  All four admin roles (view-only). Per-endpoint delivery counts and the age of the oldest stuck event (T20c).
// @Tags         admin
// @Produce      json
// @Success      200 {array} webhookHealthResponse
// @Failure      401 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/webhook-health [get]
func (h *AdminHandlers) listWebhookHealth(c *gin.Context) {
	if _, ok := AdminIdentityFromContext(c.Request.Context()); !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	items, err := h.Reader.ListWebhookHealth(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "list webhook health failed"})
		return
	}
	resp := make([]webhookHealthResponse, len(items))
	for i, it := range items {
		r := webhookHealthResponse{
			EndpointID: it.EndpointID, OwnerEmail: it.OwnerEmail, URL: it.URL, Active: it.Active,
			Pending: it.Pending, Failed: it.Failed, Delivered: it.Delivered,
			OldestPendingAgeSeconds: it.OldestPendingAgeSeconds,
		}
		if it.OldestPendingAt != nil {
			s := it.OldestPendingAt.Format(time.RFC3339)
			r.OldestPendingAt = &s
		}
		resp[i] = r
	}
	respond(c, http.StatusOK, resp)
}
