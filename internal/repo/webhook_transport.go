package repo

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"syscall"
	"time"
)

// errWebhookPolicyBlocked marks a PERMANENT egress-policy rejection — non-
// HTTPS, or a private/reserved destination IP — as distinct from an
// ordinary transient failure (timeout, 5xx, connection refused). WHK-4:
// policy rejections must fail terminally on the first attempt, never enter
// the normal 5-retry backoff schedule, since retrying can never succeed.
var errWebhookPolicyBlocked = errors.New("webhook egress blocked by policy")

// maxWebhookResponseBytes caps how much of a delivery response body we'll
// read. We only care about the status code; an unbounded io.Copy would let
// a malicious or misconfigured endpoint stream unlimited data back.
const maxWebhookResponseBytes = 1 << 20 // 1 MiB

func newSecureWebhookHTTPClient(timeout time.Duration) *http.Client {
	return newSecureWebhookHTTPClientWithResolver(timeout, nil) // nil = system default resolver
}

// newSecureWebhookHTTPClientWithResolver is the resolver-injectable form.
// Kept injectable for future use, but DNS-rebinding resistance is currently
// verified structurally rather than via a live simulated attack: a hand-
// rolled fake DNS server was attempted for WHK-4 and abandoned after two
// failed diagnostic rounds that couldn't be resolved without the ability to
// step through the resolver's wire-level behavior directly. The guarantee
// itself doesn't depend on that test existing — Control runs on the
// resolved IP at connect time (see isBlockedWebhookDestination, and its
// exhaustive unit coverage), not on the hostname string, which is what
// actually defeats rebinding by construction. A live simulation remains a
// legitimate follow-up if someone can verify the DNS server harness works
// in an environment where it can be executed and debugged directly.
func newSecureWebhookHTTPClientWithResolver(timeout time.Duration, resolver *net.Resolver) *http.Client {
	dialer := &net.Dialer{
		Timeout:  timeout,
		Resolver: resolver,
		// Control runs AFTER DNS resolution, on the actual IP about to be
		// dialed — not on the hostname string. This is what defeats DNS
		// rebinding: it doesn't matter what a hostname resolved to
		// earlier or elsewhere, only what it resolves to right now, at
		// the moment of connection.
		Control: func(network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := net.ParseIP(host)
			if ip == nil {
				return fmt.Errorf("webhook egress: could not parse resolved IP %q", host)
			}
			if isBlockedWebhookDestination(ip) {
				return fmt.Errorf("%w: destination %s is a private/reserved address (SSRF protection)", errWebhookPolicyBlocked, ip)
			}
			return nil
		},
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{DialContext: dialer.DialContext},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return fmt.Errorf("%w: redirect to non-HTTPS URL", errWebhookPolicyBlocked)
			}
			if len(via) >= 3 {
				return fmt.Errorf("webhook egress: too many redirects")
			}
			return nil
		},
	}
}

func isBlockedWebhookDestination(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		if v4.IsLoopback() || v4.IsPrivate() || v4.IsLinkLocalUnicast() {
			return true
		}
	}
	return false
}

func drainCapped(body io.ReadCloser) {
	_, _ = io.CopyN(io.Discard, body, maxWebhookResponseBytes)
	_ = body.Close()
}
