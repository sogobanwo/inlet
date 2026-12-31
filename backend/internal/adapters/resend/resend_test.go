package resend

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jes-labs/inlet/internal/usecase"
)

func TestSendEmail(t *testing.T) {
	for status, want := range map[int]string{200: "sent", 422: "refused", 400: "refused", 429: "retry", 401: "retry", 500: "retry"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			if r.URL.Path != "/emails" || r.Header.Get("Authorization") != "Bearer k" || r.Header.Get("Idempotency-Key") != "id-1" ||
				!strings.Contains(string(body), `"to":["ada@inlet.example"]`) || !strings.Contains(string(body), `"reply_to":"help@inlet.example"`) {
				t.Errorf("unexpected request: %s %v %s", r.URL, r.Header, body)
			}
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"name":"why"}`))
		}))
		c := &Client{Key: "k", From: "Inlet <a@b.co>", ReplyTo: "help@inlet.example", BaseURL: srv.URL}
		err := c.SendEmail(context.Background(), "id-1", usecase.Email{To: "ada@inlet.example", Subject: "s", Text: "t", HTML: "h"})
		got := "sent"
		if errors.Is(err, usecase.ErrEmailRefused) {
			got = "refused"
		} else if err != nil {
			got = "retry"
		}
		if got != want {
			t.Errorf("%d: got %s, want %s (%v)", status, got, want, err)
		}
		srv.Close()
	}
}
