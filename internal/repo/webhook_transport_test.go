package repo

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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

func TestSecureWebhookClient_DefeatsDNSRebinding(t *testing.T) {
	publicIP := net.ParseIP("93.184.216.34")
	privateIP := net.ParseIP("10.1.2.3")
	dnsAddr := startFakeDNSServer(t, publicIP, privateIP)

	var dialInvoked int32
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			atomic.AddInt32(&dialInvoked, 1)
			t.Logf("resolver.Dial called: network=%s address=%s (redirecting to fake server %s)", network, address, dnsAddr)
			d := net.Dialer{}
			return d.DialContext(ctx, "udp", dnsAddr)
		},
	}

	client := newSecureWebhookHTTPClientWithResolver(2*time.Second, resolver)
	client.Transport.(*http.Transport).DisableKeepAlives = true

	_, err1 := client.Get("https://rebind.test.invalid/")
	t.Logf("request 1 error: %v", err1)
	_, err2 := client.Get("https://rebind.test.invalid/")
	t.Logf("request 2 error: %v", err2)

	if atomic.LoadInt32(&dialInvoked) == 0 {
		t.Fatal("DIAGNOSTIC: our custom resolver's Dial was NEVER called — the http.Transport/Dialer wiring isn't actually using the injected Resolver, which is the real bug to fix before touching DNS packet bytes again")
	}

	if err2 == nil {
		t.Fatal("expected request 2 (private IP via rebinding) to be blocked, got no error")
	}
	if !strings.Contains(err2.Error(), "SSRF protection") {
		t.Fatalf("expected an SSRF-protection error on request 2, got: %v", err2)
	}
}

func startFakeDNSServer(t *testing.T, firstIP, secondIP net.IP) string {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.ParseIP("127.0.0.1"), Port: 0})
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	var aQueryCount int32
	go func() {
		buf := make([]byte, 512)
		for {
			n, raddr, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			query := make([]byte, n)
			copy(query, buf[:n])

			resp := buildDNSResponse(query, &aQueryCount, firstIP, secondIP)
			if resp != nil {
				_, _ = conn.WriteToUDP(resp, raddr)
			}
		}
	}()

	return conn.LocalAddr().String()
}

// buildDNSResponse constructs Header + Question (copied) + one Answer
// deliberately NOT preserving any trailing sections the query had (e.g. an
// EDNS0 OPT record, which Go's resolver attaches by default). Earlier
// attempts copied the whole query and appended the answer after it,
// leaving those extra bytes between Question and Answer violating DNS's
// required section order and causing every response to be rejected as
// malformed. This was the likely root cause of BOTH requests failing
// identically, not just request 2.
func buildDNSResponse(query []byte, aQueryCount *int32, firstIP, secondIP net.IP) []byte {
	qtype, qEnd, ok := parseQuestion(query)
	if !ok {
		return nil
	}

	header := make([]byte, 12)
	copy(header, query[:12])
	header[2], header[3] = 0x81, 0x80   // QR=1, RD=1, RA=1
	header[8], header[9] = 0x00, 0x00   // NSCOUNT = 0
	header[10], header[11] = 0x00, 0x00 // ARCOUNT = 0 explicitly drop any OPT record

	question := query[12:qEnd]

	if qtype != 1 { // not an A query valid NOERROR, 0 answers
		header[6], header[7] = 0x00, 0x00
		return append(header, question...)
	}

	n := atomic.AddInt32(aQueryCount, 1)
	ip := secondIP
	if n == 1 {
		ip = firstIP
	}
	ip4 := ip.To4()
	if ip4 == nil {
		return nil
	}

	header[6], header[7] = 0x00, 0x01 // ANCOUNT = 1
	answer := []byte{0xC0, 0x0C, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x00, 0x04}
	answer = append(answer, ip4...)

	resp := append(header, question...)
	return append(resp, answer...)
}

// parseQuestion returns QTYPE and the byte offset immediately after the
// question section (QNAME + QTYPE(2) + QCLASS(2)) QNAME is variable
// length, so this can't be a fixed offset.
func parseQuestion(query []byte) (qtype uint16, end int, ok bool) {
	if len(query) < 12 {
		return 0, 0, false
	}
	i := 12
	for i < len(query) {
		labelLen := int(query[i])
		if labelLen == 0 {
			i++
			break
		}
		i += 1 + labelLen
		if i > len(query) {
			return 0, 0, false
		}
	}
	if i+4 > len(query) {
		return 0, 0, false
	}
	return uint16(query[i])<<8 | uint16(query[i+1]), i + 4, true
}
