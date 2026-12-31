// Package resend sends email through Resend (https://resend.com/docs/api-reference/emails/send-email).
package resend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/jes-labs/inlet/internal/usecase"
)

type Client struct {
	Key     string
	From    string // "Inlet <no-reply@example.com>"
	ReplyTo string // optional
	BaseURL string // the real API when empty
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

func (c *Client) SendEmail(ctx context.Context, id string, e usecase.Email) error {
	body, err := json.Marshal(struct {
		From    string   `json:"from"`
		To      []string `json:"to"`
		ReplyTo string   `json:"reply_to,omitempty"`
		Subject string   `json:"subject"`
		Text    string   `json:"text"`
		HTML    string   `json:"html"`
	}{c.From, []string{e.To}, c.ReplyTo, e.Subject, e.Text, e.HTML})
	if err != nil {
		return err
	}
	base := c.BaseURL
	if base == "" {
		base = "https://api.resend.com"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", id)
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode < 300 {
		return nil
	}
	var answer struct {
		Name string `json:"name"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 4<<10)).Decode(&answer)
	err = fmt.Errorf("resend answered %d %s", res.StatusCode, answer.Name)
	// These are about the email itself. Anything else (a wrong key, a limit, an
	// outage) can be put right while the email waits.
	if res.StatusCode == http.StatusBadRequest || res.StatusCode == http.StatusUnprocessableEntity {
		return fmt.Errorf("%w: %w", usecase.ErrEmailRefused, err)
	}
	return err
}
