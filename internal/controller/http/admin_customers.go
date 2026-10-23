package http

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/usecase"
)

const (
	defaultCustomerPageSize = 50
	maxCustomerPageSize     = 200
	maxCustomerOffset       = 1_000_000
	maxKYCNoteLength        = 1000
)

type customerResponse struct {
	ID        string  `json:"id"`
	Email     string  `json:"email"`
	OrgName   *string `json:"org_name,omitempty"`
	KYCStatus string  `json:"kyc_status" enums:"pending,verified,rejected"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
}

type customerDetailResponse struct {
	ID          string  `json:"id"`
	Email       string  `json:"email"`
	OrgName     *string `json:"org_name,omitempty"`
	KYCStatus   string  `json:"kyc_status" enums:"pending,verified,rejected"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	WalletCount int64   `json:"wallet_count"`
}

type setKYCStatusRequest struct {
	Status string `json:"status" enums:"pending,verified,rejected" example:"verified"`
	Note   string `json:"note,omitempty" example:"documents reviewed"`
}

func toCustomerResponse(c entity.Customer) customerResponse {
	return customerResponse{
		ID: c.ID, Email: c.Email, OrgName: c.OrgName, KYCStatus: c.KYCStatus,
		CreatedAt: c.CreatedAt.Format(time.RFC3339), UpdatedAt: c.UpdatedAt.Format(time.RFC3339),
	}
}

// parsePageParam parses an optional integer query parameter within [min, max].
func parsePageParam(raw string, def, min, max int) (int, bool) {
	if raw == "" {
		return def, true
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < min || n > max {
		return 0, false
	}
	return n, true
}

// @Summary      List customers
// @Description  All four admin roles (view-only). Newest first; optional kyc_status filter; limit/offset paging.
// @Tags         admin
// @Produce      json
// @Param        kyc_status query string false "Filter by KYC status" Enums(pending, verified, rejected)
// @Param        limit query int false "Page size" default(50) minimum(1) maximum(200)
// @Param        offset query int false "Rows to skip" default(0) minimum(0)
// @Success      200 {array} customerResponse
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/customers [get]
func (h *AdminHandlers) listCustomers(c *gin.Context) {
	if _, ok := AdminIdentityFromContext(c.Request.Context()); !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}

	var filter usecase.CustomerFilter
	if raw := c.Query("kyc_status"); raw != "" {
		s, err := usecase.ParseKYCStatus(raw)
		if err != nil {
			respond(c, http.StatusBadRequest, errorResponse{Error: "kyc_status must be one of: " + usecase.KYCStatusList()})
			return
		}
		filter.KYCStatus = &s
	}
	limit, ok := parsePageParam(c.Query("limit"), defaultCustomerPageSize, 1, maxCustomerPageSize)
	if !ok {
		respond(c, http.StatusBadRequest, errorResponse{Error: "limit must be between 1 and " + strconv.Itoa(maxCustomerPageSize)})
		return
	}
	offset, ok := parsePageParam(c.Query("offset"), 0, 0, maxCustomerOffset)
	if !ok {
		respond(c, http.StatusBadRequest, errorResponse{Error: "offset must be between 0 and " + strconv.Itoa(maxCustomerOffset)})
		return
	}
	filter.Limit, filter.Offset = limit, offset

	items, err := h.Reader.ListCustomers(c.Request.Context(), filter)
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "list customers failed"})
		return
	}
	resp := make([]customerResponse, len(items))
	for i, it := range items {
		resp[i] = toCustomerResponse(it)
	}
	respond(c, http.StatusOK, resp)
}

// @Summary      Get a customer
// @Description  All four admin roles (view-only).
// @Tags         admin
// @Produce      json
// @Param        id path string true "Customer ID"
// @Success      200 {object} customerDetailResponse
// @Failure      401 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/customers/{id} [get]
func (h *AdminHandlers) getCustomer(c *gin.Context) {
	if _, ok := AdminIdentityFromContext(c.Request.Context()); !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	d, err := h.Reader.GetCustomer(c.Request.Context(), c.Param("id"))
	if errors.Is(err, usecase.ErrCustomerNotFound) || (err == nil && d == nil) {
		respond(c, http.StatusNotFound, errorResponse{Error: "customer not found"})
		return
	}
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "get customer failed"})
		return
	}
	respond(c, http.StatusOK, customerDetailResponse{
		ID: d.ID, Email: d.Email, OrgName: d.OrgName, KYCStatus: d.KYCStatus,
		CreatedAt: d.CreatedAt.Format(time.RFC3339), UpdatedAt: d.UpdatedAt.Format(time.RFC3339),
		WalletCount: d.WalletCount,
	})
}

// @Summary      Set a customer's KYC status
// @Description  Ops/superadmin. Moves kyc_status within pending | verified | rejected. Audited with a before/after diff in the same transaction (FR-TEN-3). Setting the current status again returns 409 and writes nothing.
// @Tags         admin
// @Accept       json
// @Produce      json
// @Param        id path string true "Customer ID"
// @Param        request body setKYCStatusRequest true "New status and optional note"
// @Success      204
// @Failure      400 {object} errorResponse
// @Failure      401 {object} errorResponse
// @Failure      403 {object} errorResponse
// @Failure      404 {object} errorResponse
// @Failure      409 {object} errorResponse
// @Failure      500 {object} errorResponse
// @Security     AdminSessionAuth
// @Router       /admin/customers/{id}/kyc-status [post]
func (h *AdminHandlers) setCustomerKYCStatus(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}

	var req setKYCStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	status, err := usecase.ParseKYCStatus(req.Status)
	if err != nil {
		respond(c, http.StatusBadRequest, errorResponse{Error: "status must be one of: " + usecase.KYCStatusList()})
		return
	}
	note := strings.TrimSpace(req.Note)
	if len(note) > maxKYCNoteLength {
		respond(c, http.StatusBadRequest, errorResponse{Error: "note must be at most " + strconv.Itoa(maxKYCNoteLength) + " characters"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	if err := tx.SetCustomerKYCStatus(c.Request.Context(), meta, c.Param("id"), status, note); err != nil {
		switch {
		case errors.Is(err, usecase.ErrInvalidKYCStatus):
			respond(c, http.StatusBadRequest, errorResponse{Error: "status must be one of: " + usecase.KYCStatusList()})
		case errors.Is(err, usecase.ErrCustomerNotFound):
			respond(c, http.StatusNotFound, errorResponse{Error: "customer not found"})
		case errors.Is(err, usecase.ErrKYCStatusUnchanged):
			respond(c, http.StatusConflict, errorResponse{Error: "customer already has that kyc status"})
		default:
			respond(c, http.StatusInternalServerError, errorResponse{Error: "kyc update failed"})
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
