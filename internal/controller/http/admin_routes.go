package http

import (
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/usecase"
)

type adminAuther interface {
	Login(ctx context.Context, email, password string) (string, error)
}

type AdminHandlers struct {
	Auth adminAuther // was *usecase.AdminService *usecase.AdminService already satisfies this
	Tx   usecase.AdminMutationTxBeginner
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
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
// @Description  Authenticates an admin user and returns a session token. Public — no auth required.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        request body loginRequest true "Admin credentials"
// @Success      200 {object} loginResponse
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
		respond(c, http.StatusInternalServerError, errorResponse{Error: "login failed"})
		return
	}

	respond(c, http.StatusOK, loginResponse{Token: token})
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
