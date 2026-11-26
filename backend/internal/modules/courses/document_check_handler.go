package courses

// Reachability probe for teacher-pasted document URLs so the editor can show
// a preview or revert. Server-side because browsers can't verify arbitrary
// cross-origin URLs (CORS). SSRF-hardened: http(s) only, and the dialer
// re-checks the resolved IP at connect time (covers redirects and DNS
// rebinding) rejecting loopback/private/link-local ranges.

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"
)

var docCheckClient = &http.Client{
	Timeout: 8 * time.Second,
	Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			for _, ip := range ips {
				if ip.IP.IsLoopback() || ip.IP.IsPrivate() || ip.IP.IsLinkLocalUnicast() || ip.IP.IsLinkLocalMulticast() || ip.IP.IsUnspecified() {
					return nil, errors.New("address not allowed")
				}
			}
			var d net.Dialer
			return d.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	},
}

func (h *Handler) handleDocumentCheck(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "courses:write") {
		return
	}
	if h.deps.RequireEffectiveTenant(w, r) == "" {
		return
	}
	if !outboundFetchAllowed(h.deps.AuthFromContext(r).UserID) {
		h.deps.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Terlalu banyak permintaan; coba lagi sebentar lagi", r)
		return
	}
	raw := r.URL.Query().Get("url")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		h.deps.WriteValidation(w, map[string]string{"url": "URL tidak valid"}, r)
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u.String(), nil)
	if err != nil {
		h.deps.WriteValidation(w, map[string]string{"url": "URL tidak valid"}, r)
		return
	}
	// Only headers are needed; ask for the first byte to keep it cheap on
	// servers that reject HEAD.
	req.Header.Set("Range", "bytes=0-0")
	resp, err := docCheckClient.Do(req)
	if err != nil {
		h.deps.WriteJSON(w, http.StatusOK, map[string]any{"ok": false, "reason": "unreachable"})
		return
	}
	resp.Body.Close()
	ok := resp.StatusCode < 400
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{
		"ok":          ok,
		"status":      resp.StatusCode,
		"contentType": resp.Header.Get("Content-Type"),
	})
}
