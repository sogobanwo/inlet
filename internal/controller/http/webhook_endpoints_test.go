package http

import (
	"context"
	"errors"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jes-labs/inlet/internal/entity"
	"github.com/jes-labs/inlet/internal/repo"
)

func TestCreateWebhookEndpoint_Success_Returns201(t *testing.T) {
	store := &fakeStore{createWebhookEndpointFn: func(_ context.Context, userID, environment, rawURL string) (entity.WebhookEndpoint, string, error) {
		if userID != "user-1" || environment != "sandbox" || rawURL != "https://example.test/hook" {
			t.Fatalf("unexpected args: %s %s %s", userID, environment, rawURL)
		}
		return entity.WebhookEndpoint{ID: "ep-1", UserID: userID, URL: rawURL, Environment: environment, Active: true},
			"whsec_realsecret123", nil
	}}
	h := &Handlers{Store: store}

	c, rec := newTestContext("POST", "/v1/webhook-endpoints", createWebhookEndpointRequest{URL: "https://example.test/hook"},
		&CustomerIdentity{UserID: "user-1", Environment: "sandbox"}, nil)
	h.createWebhookEndpoint(c)

	if rec.Code != 201 {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	resp := decodeJSON[webhookEndpointResponse](t, rec)
	if resp.SigningSecret != "whsec_realsecret123" {
		t.Fatalf("expected the raw secret in the response, got %q", resp.SigningSecret)
	}
	if resp.ID != "ep-1" || resp.URL != "https://example.test/hook" || !resp.Active {
		t.Fatalf("unexpected response: %+v", resp)
	}
}

func TestCreateWebhookEndpoint_MissingURL_Returns400(t *testing.T) {
	h := &Handlers{Store: &fakeStore{}}
	c, rec := newTestContext("POST", "/v1/webhook-endpoints", createWebhookEndpointRequest{},
		&CustomerIdentity{UserID: "user-1"}, nil)
	h.createWebhookEndpoint(c)
	if rec.Code != 400 {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestCreateWebhookEndpoint_MissingIdentity_Returns401(t *testing.T) {
	h := &Handlers{Store: &fakeStore{}}
	c, rec := newTestContext("POST", "/v1/webhook-endpoints", createWebhookEndpointRequest{URL: "https://example.test/hook"}, nil, nil)
	h.createWebhookEndpoint(c)
	if rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestCreateWebhookEndpoint_NonHTTPS_Returns400(t *testing.T) {
	store := &fakeStore{createWebhookEndpointFn: func(context.Context, string, string, string) (entity.WebhookEndpoint, string, error) {
		return entity.WebhookEndpoint{}, "", repo.ErrInvalidWebhookURL
	}}
	h := &Handlers{Store: store}
	c, rec := newTestContext("POST", "/v1/webhook-endpoints", createWebhookEndpointRequest{URL: "http://example.test/hook"},
		&CustomerIdentity{UserID: "user-1"}, nil)
	h.createWebhookEndpoint(c)
	if rec.Code != 400 {
		t.Fatalf("expected 400 for non-HTTPS url, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateWebhookEndpoint_StoreError_Returns500(t *testing.T) {
	store := &fakeStore{createWebhookEndpointFn: func(context.Context, string, string, string) (entity.WebhookEndpoint, string, error) {
		return entity.WebhookEndpoint{}, "", errors.New("db boom")
	}}
	h := &Handlers{Store: store}
	c, rec := newTestContext("POST", "/v1/webhook-endpoints", createWebhookEndpointRequest{URL: "https://example.test/hook"},
		&CustomerIdentity{UserID: "user-1"}, nil)
	h.createWebhookEndpoint(c)
	if rec.Code != 500 {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}

func TestDeactivateWebhookEndpoint_Success_Returns204(t *testing.T) {
	store := &fakeStore{deactivateWebhookEndpointFn: func(_ context.Context, endpointID, userID string) error {
		if endpointID != "ep-1" || userID != "user-1" {
			t.Fatalf("unexpected args: %s %s", endpointID, userID)
		}
		return nil
	}}
	h := &Handlers{Store: store}

	c, rec := newTestContext("DELETE", "/v1/webhook-endpoints/ep-1", nil,
		&CustomerIdentity{UserID: "user-1"}, gin.Params{{Key: "id", Value: "ep-1"}})
	h.deactivateWebhookEndpoint(c)

	if rec.Code != 204 {
		t.Fatalf("expected 204, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestDeactivateWebhookEndpoint_NotFoundOrCrossTenant_Returns404(t *testing.T) {
	store := &fakeStore{deactivateWebhookEndpointFn: func(context.Context, string, string) error {
		return repo.ErrWebhookEndpointNotFound
	}}
	h := &Handlers{Store: store}
	c, rec := newTestContext("DELETE", "/v1/webhook-endpoints/ep-1", nil,
		&CustomerIdentity{UserID: "user-1"}, gin.Params{{Key: "id", Value: "ep-1"}})
	h.deactivateWebhookEndpoint(c)
	if rec.Code != 404 {
		t.Fatalf("expected 404, got %d", rec.Code)
	}
}

func TestDeactivateWebhookEndpoint_MissingIdentity_Returns401(t *testing.T) {
	h := &Handlers{Store: &fakeStore{}}
	c, rec := newTestContext("DELETE", "/v1/webhook-endpoints/ep-1", nil, nil, gin.Params{{Key: "id", Value: "ep-1"}})
	h.deactivateWebhookEndpoint(c)
	if rec.Code != 401 {
		t.Fatalf("expected 401, got %d", rec.Code)
	}
}

func TestDeactivateWebhookEndpoint_StoreError_Returns500(t *testing.T) {
	store := &fakeStore{deactivateWebhookEndpointFn: func(context.Context, string, string) error {
		return errors.New("db boom")
	}}
	h := &Handlers{Store: store}
	c, rec := newTestContext("DELETE", "/v1/webhook-endpoints/ep-1", nil,
		&CustomerIdentity{UserID: "user-1"}, gin.Params{{Key: "id", Value: "ep-1"}})
	h.deactivateWebhookEndpoint(c)
	if rec.Code != 500 {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
}
