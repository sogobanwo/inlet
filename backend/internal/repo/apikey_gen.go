package repo

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

const apiKeyRawByteLen = 32

// generateRawAPIKey produces the raw, shown-once credential. Prefix
// matches this project's established inlet_ convention (not the issue
// text's stale wsp_ prefixes — see the SDK's own doc comments and the
// manual seed script used for API-1's live check).
func generateRawAPIKey(environment string) (string, error) {
	b := make([]byte, apiKeyRawByteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	prefix := "inlet_sandbox_"
	if environment == "production" {
		prefix = "inlet_live_"
	}
	return prefix + hex.EncodeToString(b), nil
}

func hashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

const webhookSecretByteLen = 32

// generateWebhookSigningSecret is plaintext by design, unlike API keys —
// the dispatcher needs the actual secret value to COMPUTE HMAC signatures
// on every delivery (WHK-2's ClaimDueWebhook already selects it in
// plaintext), not compare against a hash. Shown to the customer exactly
// once at creation, same as Stripe's webhook-secret model.
func generateWebhookSigningSecret() (string, error) {
	b := make([]byte, webhookSecretByteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "whsec_" + hex.EncodeToString(b), nil
}

const staffPasswordByteLen = 24

func generateStaffPassword() (string, error) {
	b := make([]byte, staffPasswordByteLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
