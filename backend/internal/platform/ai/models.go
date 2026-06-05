package ai

import (
	"encoding/json"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"
)

type providerBaseURLError string

func (e providerBaseURLError) Error() string { return string(e) }

const (
	errProviderBaseURLInvalid = providerBaseURLError("Base URL must be a valid URL")
	errProviderBaseURLScheme  = providerBaseURLError("Base URL must use https:// or an explicitly allowlisted HTTP origin")
	errProviderBaseURLPrivate = providerBaseURLError("Base URL must not target localhost or private networks")
)

type ModelInfo struct {
	ID string `json:"id"`
}

func ValidateProviderRequest(baseURL, apiKey string) map[string]string {
	fields := map[string]string{}
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		fields["baseUrl"] = "AI Base URL is required"
	}
	if strings.TrimSpace(apiKey) == "" {
		fields["apiKey"] = "API Key is required"
	}
	if baseURL != "" {
		if err := ValidateProviderBaseURL(baseURL); err != nil {
			fields["baseUrl"] = err.Error()
		}
	}
	return fields
}

func ValidateProviderBaseURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || u.Host == "" {
		return errProviderBaseURLInvalid
	}
	if u.Scheme != "https" && !providerHTTPOriginAllowed(u) {
		return errProviderBaseURLScheme
	}
	host := strings.TrimSuffix(u.Hostname(), ".")
	if host == "" {
		return errProviderBaseURLInvalid
	}
	if strings.EqualFold(host, "localhost") {
		return errProviderBaseURLPrivate
	}
	if ip, err := netip.ParseAddr(host); err == nil && isBlockedProviderIP(ip) {
		return errProviderBaseURLPrivate
	}
	return nil
}

func providerHTTPOriginAllowed(u *url.URL) bool {
	if u == nil || u.Scheme != "http" || u.Host == "" {
		return false
	}
	allowed := strings.Split(os.Getenv("AI_PROVIDER_ALLOWED_HTTP_ORIGINS"), ",")
	origin := "http://" + strings.ToLower(strings.TrimSpace(u.Host))
	for _, item := range allowed {
		item = strings.TrimRight(strings.ToLower(strings.TrimSpace(item)), "/")
		if item == origin {
			return true
		}
	}
	return false
}

func isBlockedProviderIP(ip netip.Addr) bool {
	if ip.Is4In6() {
		ip = ip.Unmap()
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	blocked := []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("169.254.0.0/16"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("::/128"),
		netip.MustParsePrefix("::1/128"),
		netip.MustParsePrefix("64:ff9b::/96"),
		netip.MustParsePrefix("100::/64"),
		netip.MustParsePrefix("2001::/23"),
		netip.MustParsePrefix("2001:db8::/32"),
		netip.MustParsePrefix("fc00::/7"),
		netip.MustParsePrefix("fe80::/10"),
		// Cloud instance metadata service.
		netip.MustParsePrefix("169.254.169.254/32"),
	}
	for _, prefix := range blocked {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}

func ResolveProviderBaseURLHost(raw string, lookup func(string) ([]net.IP, error)) error {
	if err := ValidateProviderBaseURL(raw); err != nil {
		return err
	}
	if lookup == nil {
		lookup = net.LookupIP
	}
	u, _ := url.Parse(strings.TrimSpace(raw))
	ips, err := lookup(u.Hostname())
	if err != nil {
		return err
	}
	for _, ip := range ips {
		if addr, ok := netip.AddrFromSlice(ip); ok && isBlockedProviderIP(addr) {
			return errProviderBaseURLPrivate
		}
	}
	return nil
}

func ParseModels(raw []byte) []ModelInfo {
	var models []ModelInfo
	_ = json.Unmarshal(raw, &models)
	if models == nil {
		return []ModelInfo{}
	}
	return models
}

func ChooseDefaultModel(selected string, models []ModelInfo) string {
	selected = strings.TrimSpace(selected)
	if selected != "" {
		for _, m := range models {
			if m.ID == selected {
				return selected
			}
		}
	}
	if len(models) > 0 {
		return models[0].ID
	}
	return selected
}

func FilterModelIDs(ids []string, models []ModelInfo) []ModelInfo {
	allowed := map[string]bool{}
	for _, m := range models {
		allowed[m.ID] = true
	}
	out := []ModelInfo{}
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" && allowed[id] && !seen[id] {
			out = append(out, ModelInfo{ID: id})
			seen[id] = true
		}
	}
	return out
}
