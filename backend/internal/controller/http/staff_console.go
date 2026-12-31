package http

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/usecase"
)

const (
	defaultStaffPageSize = 50
	maxStaffPageSize     = 200
	maxStaffOffset       = 1_000_000
)

// StaffConsole backs the staff console's own pages. Who may call each one is
// decided in router.go.
type StaffConsole interface {
	StaffAssets(ctx context.Context) ([]entity.StaffAsset, error)
	StaffTransfers(ctx context.Context, status, search *string, limit, offset int) ([]entity.StaffTransfer, error)
	StaffRoutesForTransfer(ctx context.Context, transferID, search string) ([]entity.StaffRoute, error)
	StaffAudit(ctx context.Context, limit, offset int) ([]entity.StaffAuditEntry, error)
	StaffMembers(ctx context.Context) ([]entity.StaffMember, error)
	StaffMember(ctx context.Context, id string) (entity.StaffMember, error)
	StaffAddresses(ctx context.Context) ([]entity.StaffAddress, error)
	StaffAPIKeys(ctx context.Context, customerID string) ([]entity.StaffAPIKey, error)
	EndAdminSession(ctx context.Context, tokenHash string) error
}

func respondStaff[T any](c *gin.Context, data T, err error) {
	if err != nil {
		_ = c.Error(err)
		respond(c, http.StatusInternalServerError, errorResponse{Error: "Inlet couldn't load this. Try again."})
		return
	}
	respond(c, http.StatusOK, data)
}

// staffPage reads limit and offset, answering 400 itself if they are invalid.
func staffPage(c *gin.Context) (limit, offset int, ok bool) {
	limit, okLimit := parsePageParam(c.Query("limit"), defaultStaffPageSize, 1, maxStaffPageSize)
	offset, okOffset := parsePageParam(c.Query("offset"), 0, 0, maxStaffOffset)
	if !okLimit || !okOffset {
		respond(c, http.StatusBadRequest, errorResponse{Error: "limit must be 1 to " + strconv.Itoa(maxStaffPageSize) + ", and offset 0 or more"})
		return 0, 0, false
	}
	return limit, offset, true
}

func optionalQuery(c *gin.Context, name string) *string {
	if v := strings.TrimSpace(c.Query(name)); v != "" {
		return &v
	}
	return nil
}

func (h *AdminHandlers) listStaffAssets(c *gin.Context) {
	items, err := h.Console.StaffAssets(c.Request.Context())
	respondStaff(c, items, err)
}

func (h *AdminHandlers) listStaffTransfers(c *gin.Context) {
	limit, offset, ok := staffPage(c)
	if !ok {
		return
	}
	items, err := h.Console.StaffTransfers(c.Request.Context(), optionalQuery(c, "status"), optionalQuery(c, "q"), limit, offset)
	respondStaff(c, items, err)
}

func (h *AdminHandlers) listRoutesForTransfer(c *gin.Context) {
	items, err := h.Console.StaffRoutesForTransfer(c.Request.Context(), c.Param("id"), strings.TrimSpace(c.Query("q")))
	respondStaff(c, items, err)
}

func (h *AdminHandlers) listAudit(c *gin.Context) {
	limit, offset, ok := staffPage(c)
	if !ok {
		return
	}
	items, err := h.Console.StaffAudit(c.Request.Context(), limit, offset)
	respondStaff(c, items, err)
}

func (h *AdminHandlers) listStaff(c *gin.Context) {
	items, err := h.Console.StaffMembers(c.Request.Context())
	respondStaff(c, items, err)
}

func (h *AdminHandlers) listMonitoredAccounts(c *gin.Context) {
	items, err := h.Console.StaffAddresses(c.Request.Context())
	respondStaff(c, items, err)
}

func (h *AdminHandlers) me(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	member, err := h.Console.StaffMember(c.Request.Context(), identity.AdminUserID)
	respondStaff(c, member, err)
}

// logout ends the session the request was made with.
func (h *AdminHandlers) logout(c *gin.Context) {
	token := strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
	sum := sha256.Sum256([]byte(token))
	if err := h.Console.EndAdminSession(c.Request.Context(), hex.EncodeToString(sum[:])); err != nil {
		_ = c.Error(err)
		respond(c, http.StatusInternalServerError, errorResponse{Error: "sign out failed"})
		return
	}
	c.Status(http.StatusNoContent)
	c.Writer.WriteHeaderNow()
}

// setAssetApproval serves both /approve and /withdraw-approval.
func (h *AdminHandlers) setAssetApproval(approved bool) gin.HandlerFunc {
	return func(c *gin.Context) {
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
		err = tx.SetAssetApproval(c.Request.Context(), meta, c.Param("id"), approved)
		if errors.Is(err, usecase.ErrNotFound) {
			respond(c, http.StatusNotFound, errorResponse{Error: "token not found"})
			return
		}
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			_ = c.Error(err)
			respond(c, http.StatusInternalServerError, errorResponse{Error: "token update failed"})
			return
		}
		c.Status(http.StatusNoContent)
		c.Writer.WriteHeaderNow()
	}
}

func (h *AdminHandlers) listAPIKeys(c *gin.Context) {
	items, err := h.Console.StaffAPIKeys(c.Request.Context(), c.Param("id"))
	respondStaff(c, items, err)
}

type createCustomerRequest struct {
	Email   string `json:"email"`
	OrgName string `json:"org_name"`
}

func (h *AdminHandlers) createCustomer(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	var req createCustomerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	email, orgName := strings.ToLower(strings.TrimSpace(req.Email)), strings.TrimSpace(req.OrgName)
	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email || len(email) > 255 || len(orgName) > 255 {
		respond(c, http.StatusBadRequest, errorResponse{Error: "a valid email is required"})
		return
	}

	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	id, err := tx.CreateCustomer(c.Request.Context(), meta, email, orgName)
	if errors.Is(err, usecase.ErrDuplicateEmail) {
		respond(c, http.StatusConflict, errorResponse{Error: "a customer with this email already exists"})
		return
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		_ = c.Error(err)
		respond(c, http.StatusInternalServerError, errorResponse{Error: "create customer failed"})
		return
	}
	respond(c, http.StatusCreated, gin.H{"id": id})
}

// createOwnerLink emails a customer's owner a one-time link, unseen by staff. It
// opens their dashboard for the first time, or lets them back in.
func (h *AdminHandlers) createOwnerLink(c *gin.Context) {
	identity, ok := AdminIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing admin identity"})
		return
	}
	token, hash, expiresAt, err := usecase.NewInviteToken()
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not make a link"})
		return
	}
	tx, err := h.Tx.BeginAdminMutationTx(c.Request.Context())
	if err != nil {
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not start mutation"})
		return
	}
	defer func() { _ = tx.Rollback() }()

	meta := usecase.AdminMutationMeta{AdminUserID: identity.AdminUserID, IPAddress: c.Request.RemoteAddr}
	email, err := tx.CreateOwnerLink(c.Request.Context(), meta, c.Param("id"), hash, expiresAt, func(email string) usecase.Email {
		return h.Emails.OwnerLink(email, token)
	})
	if err == nil {
		err = tx.Commit()
	}
	switch {
	case errors.Is(err, usecase.ErrCustomerNotFound):
		respond(c, http.StatusNotFound, errorResponse{Error: "customer not found"})
	case errors.Is(err, usecase.ErrDuplicateEmail):
		respond(c, http.StatusConflict, errorResponse{Error: "this email belongs to a person in another business"})
	case errors.Is(err, usecase.ErrTeamFull):
		respond(c, http.StatusConflict, errorResponse{Error: "this business's team is full"})
	case err != nil:
		_ = c.Error(err)
		respond(c, http.StatusInternalServerError, errorResponse{Error: "could not make a link"})
	default:
		respond(c, http.StatusCreated, gin.H{"email": email, "expires_at": expiresAt})
	}
}
