package repo

import (
	"net"
	"testing"
)

func TestIsBlockedWebhookDestination(t *testing.T) {
	cases := []struct {
		name    string
		ip      string
		blocked bool
	}{
		{"AWS/GCP metadata endpoint", "169.254.169.254", true},
		{"private 10.x", "10.0.0.1", true},
		{"private 172.16.x", "172.16.0.1", true},
		{"private 192.168.x", "192.168.1.1", true},
		{"loopback v4", "127.0.0.1", true},
		{"loopback v6", "::1", true},
		{"link-local v6", "fe80::1", true},
		{"unique-local v6 (fc00::/7)", "fc00::1", true},
		{"unspecified", "0.0.0.0", true},
		{"multicast", "224.0.0.1", true},
		{"public v4", "93.184.216.34", false},
		{"public v6 (google dns)", "2001:4860:4860::8888", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ip := net.ParseIP(tc.ip)
			if ip == nil {
				t.Fatalf("failed to parse test IP %q", tc.ip)
			}
			got := isBlockedWebhookDestination(ip)
			if got != tc.blocked {
				t.Fatalf("isBlockedWebhookDestination(%s) = %v, want %v", tc.ip, got, tc.blocked)
			}
		})
	}
}
