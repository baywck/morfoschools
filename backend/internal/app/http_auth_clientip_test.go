package app

import (
	"log/slog"
	"net/http"
	"testing"
)

func testApp(trustedCIDRs string) *App {
	return &App{
		cfg:    Config{TrustedProxyCIDRs: trustedCIDRs},
		logger: slog.Default(),
	}
}

func reqFrom(remoteAddr string, headers map[string]string) *http.Request {
	r, _ := http.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	r.RemoteAddr = remoteAddr
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	return r
}

// The bug this pins: honouring X-Forwarded-For from any caller let one host
// defeat the login rate limiter completely by rotating the header, because
// every request looked like a different client.
func TestClientIPIgnoresForwardedHeadersFromUntrustedPeer(t *testing.T) {
	a := testApp("") // no proxy configured — the default

	for _, headers := range []map[string]string{
		{"X-Forwarded-For": "10.9.9.1"},
		{"X-Forwarded-For": "10.9.9.2, 203.0.113.7"},
		{"X-Real-IP": "10.9.9.3"},
		{"X-Forwarded-For": "10.9.9.4", "X-Real-IP": "10.9.9.5"},
	} {
		got := a.clientIP(reqFrom("198.51.100.20:44321", headers))
		if got != "198.51.100.20" {
			t.Fatalf("headers %v: clientIP = %q, want the real peer 198.51.100.20", headers, got)
		}
	}
}

func TestClientIPTrustsForwardedHeadersOnlyBehindConfiguredProxy(t *testing.T) {
	a := testApp("10.0.0.0/8")

	// Connection genuinely arrives from the proxy range: believe the header.
	if got := a.clientIP(reqFrom("10.1.2.3:5000", map[string]string{
		"X-Forwarded-For": "203.0.113.9, 10.1.2.3",
	})); got != "203.0.113.9" {
		t.Fatalf("clientIP behind trusted proxy = %q, want 203.0.113.9", got)
	}

	// Same header, but the peer is not the proxy: ignore it.
	if got := a.clientIP(reqFrom("198.51.100.20:5000", map[string]string{
		"X-Forwarded-For": "203.0.113.9",
	})); got != "198.51.100.20" {
		t.Fatalf("clientIP from untrusted peer = %q, want 198.51.100.20", got)
	}

	// X-Real-IP gets the same treatment as X-Forwarded-For.
	if got := a.clientIP(reqFrom("10.1.2.3:5000", map[string]string{
		"X-Real-IP": "203.0.113.11",
	})); got != "203.0.113.11" {
		t.Fatalf("clientIP with X-Real-IP behind proxy = %q, want 203.0.113.11", got)
	}
}

func TestClientIPAcceptsBareIPInTrustedProxyConfig(t *testing.T) {
	a := testApp("172.18.0.5")
	if got := a.clientIP(reqFrom("172.18.0.5:5000", map[string]string{
		"X-Forwarded-For": "203.0.113.9",
	})); got != "203.0.113.9" {
		t.Fatalf("bare-IP proxy entry not honoured: got %q", got)
	}
}

// The limiter must still stop a real attacker once the header trick is gone.
func TestLoginLimiterBlocksAfterThresholdForOneAddress(t *testing.T) {
	l := newLoginLimiter()
	for i := 0; i < 10; i++ {
		if !l.allow("198.51.100.20") {
			t.Fatalf("attempt %d blocked too early", i+1)
		}
	}
	if l.allow("198.51.100.20") {
		t.Fatal("11th attempt from the same address must be blocked")
	}
	// A different address is unaffected.
	if !l.allow("198.51.100.21") {
		t.Fatal("unrelated address must not be blocked")
	}
}
