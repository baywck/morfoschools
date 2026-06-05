package ai

import (
	"net"
	"testing"
)

func TestValidateProviderBaseURLRejectsLocalAndPrivateTargets(t *testing.T) {
	bad := []string{
		"http://api.openai.com/v1",
		"https://localhost:11434/v1",
		"https://127.0.0.1:11434/v1",
		"https://0.0.0.0/v1",
		"https://10.0.0.5/v1",
		"https://172.16.0.5/v1",
		"https://192.168.1.5/v1",
		"https://169.254.169.254/latest/meta-data",
		"https://[::1]/v1",
		"https://[fc00::1]/v1",
	}
	for _, raw := range bad {
		if err := ValidateProviderBaseURL(raw); err == nil {
			t.Fatalf("expected %q to be rejected", raw)
		}
	}
}

func TestValidateProviderBaseURLAllowsHTTPSPublicHostname(t *testing.T) {
	if err := ValidateProviderBaseURL("https://api.openai.com/v1"); err != nil {
		t.Fatalf("expected public https provider URL to be allowed: %v", err)
	}
}

func TestValidateProviderBaseURLAllowsExplicitHTTPProxyOrigin(t *testing.T) {
	t.Setenv("AI_PROVIDER_ALLOWED_HTTP_ORIGINS", "http://43.156.68.104:20128")
	if err := ValidateProviderBaseURL("http://43.156.68.104:20128/v1"); err != nil {
		t.Fatalf("expected allowlisted HTTP provider URL to be allowed: %v", err)
	}
}

func TestValidateProviderBaseURLRejectsUnlistedHTTPProxyOrigin(t *testing.T) {
	t.Setenv("AI_PROVIDER_ALLOWED_HTTP_ORIGINS", "http://43.156.68.104:20128")
	if err := ValidateProviderBaseURL("http://43.156.68.104:9999/v1"); err == nil {
		t.Fatal("expected unlisted HTTP provider origin to be rejected")
	}
}

func TestResolveProviderBaseURLHostRejectsDNSResolvingToPrivateIP(t *testing.T) {
	err := ResolveProviderBaseURLHost("https://provider.example/v1", func(host string) ([]net.IP, error) {
		if host != "provider.example" {
			t.Fatalf("unexpected host lookup %q", host)
		}
		return []net.IP{net.ParseIP("10.0.0.10")}, nil
	})
	if err == nil {
		t.Fatal("expected private DNS result to be rejected")
	}
}

func TestResolveProviderBaseURLHostAllowsPublicDNSResult(t *testing.T) {
	err := ResolveProviderBaseURLHost("https://provider.example/v1", func(host string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("93.184.216.34")}, nil
	})
	if err != nil {
		t.Fatalf("expected public DNS result to be allowed: %v", err)
	}
}
