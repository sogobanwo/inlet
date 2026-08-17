package http

import (
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/repo"
)

type createWebhookEndpointRequest struct {
	URL string `json:"url"`
}

type webhookEndpointResponse struct {
	ID            string `json:"id"`
	URL           string `json:"url"`
	SigningSecret string `json:"signing_secret,omitempty"` // present ONLY on create matches SDK's WebhookEndpoint.signingSecret
	Active        bool   `json:"active"`
}

// createWebhookEndpoint: POST /v1/webhook-endpoints — signing secret
// generated server-side, returned exactly once (WHK-3 / FR-TEN-2's same
// show-once principle applied to a different secret type).
func (h *Handlers) createWebhookEndpoint(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}
	var req createWebhookEndpointRequest
	if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
		respond(c, http.StatusBadRequest, errorResponse{Error: "invalid request body"})
		return
	}
	if req.URL == "" {
		respond(c, http.StatusBadRequest, errorResponse{Error: "url is required"})
		return
	}

	endpoint, secret, err := h.Store.CreateWebhookEndpoint(c.Request.Context(), identity.UserID, identity.Environment, req.URL)
	if err != nil {
		if errors.Is(err, repo.ErrInvalidWebhookURL) {
			respond(c, http.StatusBadRequest, errorResponse{Error: "webhook url must use https"})
			return
		}
		respond(c, http.StatusInternalServerError, errorResponse{Error: "create webhook endpoint failed"})
		return
	}

	respond(c, http.StatusCreated, webhookEndpointResponse{
		ID: endpoint.ID, URL: endpoint.URL, SigningSecret: secret, Active: endpoint.Active,
	})
}

// deactivateWebhookEndpoint: DELETE /v1/webhook-endpoints/:id
func (h *Handlers) deactivateWebhookEndpoint(c *gin.Context) {
	identity, ok := CustomerIdentityFromContext(c.Request.Context())
	if !ok {
		respond(c, http.StatusUnauthorized, errorResponse{Error: "missing customer identity"})
		return
	}
	id := c.Param("id")

	if err := h.Store.DeactivateWebhookEndpoint(c.Request.Context(), id, identity.UserID); err != nil {
		if errors.Is(err, repo.ErrWebhookEndpointNotFound) {
			respond(c, http.StatusNotFound, errorResponse{Error: "webhook endpoint not found"})
			return
		}
		respond(c, http.StatusInternalServerError, errorResponse{Error: "deactivate failed"})
		return
	}
	c.Status(http.StatusNoContent)
	c.Writer.WriteHeaderNow()
}
