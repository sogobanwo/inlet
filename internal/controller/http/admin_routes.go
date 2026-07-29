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
