package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/jes-labs/inlet/internal/usecase"
)

type adminAuther interface {
	Login(ctx context.Context, email, password string) (string, error)
}

type AdminHandlers struct {
	Auth adminAuther // was *usecase.AdminService — *usecase.AdminService already satisfies this
	Tx   usecase.AdminMutationTxBeginner
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginResponse struct {
	Token string `json:"token"`
}

func (h *AdminHandlers) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respond(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	token, err := h.Auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, usecase.ErrInvalidCredentials) {
			respond(w, http.StatusUnauthorized, errorResponse{Error: "invalid email or password"})
			return
		}
		respond(w, http.StatusInternalServerError, errorResponse{Error: "login failed"})
		return
	}
	respond(w, http.StatusOK, loginResponse{Token: token})
}

type createMonitoredAccountRequest struct {
	ChainID string `json:"chain_id"`
	Address string `json:"address"`
}

type monitoredAccountResponse struct {
	ID string `json:"id"`
}

// createMonitoredAccount: POST /admin/monitored-accounts (ING-8 / FR-ACC-1).
func (h *AdminHandlers) createMonitoredAccount(w http.ResponseWriter, r *http.Request) {
	identity, ok := AdminIdentityFromContext(r.Context())
	if !ok {
		respond(w, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	var req createMonitoredAccountRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respond(w, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.ChainID == "" || req.Address == "" {
		respond(w, http.StatusBadRequest, errorResponse{Error: "chain_id and address are required"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(r.Context())
	if err != nil {
		respond(w, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: r.RemoteAddr}
	id, err := tx.CreateMonitoredAccount(r.Context(), meta, req.ChainID, req.Address)
	if err != nil {
		if errors.Is(err, usecase.ErrDuplicateAddress) {
			respond(w, http.StatusConflict, errorResponse{Error: "address already monitored on this chain"})
			return
		}
		respond(w, http.StatusInternalServerError, errorResponse{Error: "create failed"})
		return
	}
	if err := tx.Commit(); err != nil {
		respond(w, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}
	respond(w, http.StatusCreated, monitoredAccountResponse{ID: id})
}

// deactivateMonitoredAccount: DELETE /admin/monitored-accounts/{id} — never
// hard-delete, matching this schema's RESTRICT convention elsewhere.
func (h *AdminHandlers) deactivateMonitoredAccount(w http.ResponseWriter, r *http.Request) {
	identity, ok := AdminIdentityFromContext(r.Context())
	if !ok {
		respond(w, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	id := r.PathValue("id")
	if id == "" {
		respond(w, http.StatusBadRequest, errorResponse{Error: "missing id"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(r.Context())
	if err != nil {
		respond(w, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: r.RemoteAddr}
	if err := tx.DeactivateMonitoredAccount(r.Context(), meta, id); err != nil {
		if errors.Is(err, usecase.ErrNotFound) {
			respond(w, http.StatusNotFound, errorResponse{Error: "monitored account not found"})
			return
		}
		respond(w, http.StatusInternalServerError, errorResponse{Error: "deactivate failed"})
		return
	}
	if err := tx.Commit(); err != nil {
		respond(w, http.StatusInternalServerError, errorResponse{Error: "commit failed"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
