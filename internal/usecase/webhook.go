package usecase

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// BackoffSchedule implements FR-WHK-4 / IMPLEMENTATION.md §8.
var BackoffSchedule = []time.Duration{
	1 * time.Minute,
	5 * time.Minute,
	30 * time.Minute,
	2 * time.Hour,
	12 * time.Hour,
}

// NextRetry returns the delay before attempt retryCount+1, or terminal=true
// once the schedule is exhausted (delivery_status -> 'failed').
func NextRetry(retryCount int) (delay time.Duration, terminal bool) {
	if retryCount >= len(BackoffSchedule) {
		return 0, true
	}
	return BackoffSchedule[retryCount], false
}

// Sign computes HMAC-SHA256(secret, "<ts>." + body), hex-encoded.
func Sign(secret string, ts int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%d.", ts)
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

// SignatureHeader renders the X-Inlet-Signature value. Receivers must verify
// the HMAC and reject |now - t| > 300s (IMPLEMENTATION.md §8).
func SignatureHeader(secret string, ts int64, body []byte) string {
	return fmt.Sprintf("t=%d, v1=%s", ts, Sign(secret, ts, body))
}
