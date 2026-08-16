package repo

import (
	"fmt"
	"net"
	"net/http"
	"syscall"
	"time"
)

// newSecureWebhookHTTPClient builds an http.Client for webhook delivery
// enforcing IMPLEMENTATION.md §10: HTTPS only, and blocks connections to
// private/loopback/link-local ranges (including cloud metadata endpoints
// like 169.254.169.254). The check runs on the ACTUAL resolved IP via
// Dialer.Control — called after DNS resolution, before the TCP connection
// opens — not just on the hostname, so a DNS-rebinding attack (a public
// hostname that later resolves to a private IP) can't bypass it. Every
// redirect hop is re-validated for scheme; nothing here re-checks the IP
// on redirect targets, since CheckRedirect triggers a fresh DialContext
// call for the new host, which re-runs the same Control check naturally.
func newSecureWebhookHTTPClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout: timeout,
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
				return fmt.Errorf("webhook egress: destination %s is a private/reserved address, blocked (SSRF protection)", ip)
			}
			return nil
		},
	}

	return &http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{DialContext: dialer.DialContext},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if req.URL.Scheme != "https" {
				return fmt.Errorf("webhook egress: redirect to non-HTTPS URL blocked")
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
