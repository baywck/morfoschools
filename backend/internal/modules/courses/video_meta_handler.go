package courses

// YouTube metadata proxy for the lesson editor preview. Server-side fetch
// avoids browser CORS and needs no API key: title/author/thumbnail come from
// the public oEmbed endpoint, duration from lengthSeconds on the watch page.
// Only the extracted 11-char video ID is ever interpolated into outbound
// URLs, so arbitrary user URLs cannot be proxied (no SSRF surface).

import (
	"encoding/json"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

var (
	youtubeIDRe       = regexp.MustCompile(`(?:youtube\.com/(?:watch\?(?:.*&)?v=|embed/|shorts/)|youtu\.be/)([A-Za-z0-9_-]{6,20})`)
	lengthSecondsRe   = regexp.MustCompile(`"lengthSeconds":"(\d+)"`)
	videoMetaHTTPOnce = &http.Client{Timeout: 6 * time.Second}
)

// outboundFetchAllowed is a fixed-window per-user limiter shared by the
// endpoints that make the server fetch external URLs (video-meta,
// document-check) so an authed account can't turn us into a probe farm.
var outboundFetch = struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}{hits: map[string][]time.Time{}}

func outboundFetchAllowed(userID string) bool {
	const perMinute = 20
	now := time.Now()
	cutoff := now.Add(-time.Minute)
	outboundFetch.mu.Lock()
	defer outboundFetch.mu.Unlock()
	kept := outboundFetch.hits[userID][:0]
	for _, t := range outboundFetch.hits[userID] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= perMinute {
		outboundFetch.hits[userID] = kept
		return false
	}
	outboundFetch.hits[userID] = append(kept, now)
	return true
}

// videoMetaCache: successful lookups keyed by video ID. Metadata is stable;
// 6h TTL, hard cap so probing random IDs can't grow memory unbounded.
type cachedVideoMeta struct {
	data map[string]any
	exp  time.Time
}

var (
	videoMetaCache sync.Map
	videoMetaCount atomic.Int64
)

func (h *Handler) handleVideoMeta(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "courses:read") {
		return
	}
	if h.deps.RequireEffectiveTenant(w, r) == "" {
		return
	}
	m := youtubeIDRe.FindStringSubmatch(r.URL.Query().Get("url"))
	if m == nil {
		h.deps.WriteValidation(w, map[string]string{"url": "Bukan URL YouTube yang dikenali"}, r)
		return
	}
	videoID := m[1]

	if c, ok := videoMetaCache.Load(videoID); ok {
		if cached := c.(cachedVideoMeta); time.Now().Before(cached.exp) {
			h.deps.WriteJSON(w, http.StatusOK, cached.data)
			return
		}
		videoMetaCache.Delete(videoID)
		videoMetaCount.Add(-1)
	}
	if !outboundFetchAllowed(h.deps.AuthFromContext(r).UserID) {
		h.deps.WriteError(w, http.StatusTooManyRequests, "rate_limited", "Terlalu banyak permintaan; coba lagi sebentar lagi", r)
		return
	}

	out := map[string]any{"videoId": videoID}

	// oEmbed: title, channel, thumbnail.
	if resp, err := videoMetaHTTPOnce.Get("https://www.youtube.com/oembed?format=json&url=https://www.youtube.com/watch?v=" + videoID); err == nil {
		var meta struct {
			Title        string `json:"title"`
			AuthorName   string `json:"author_name"`
			ThumbnailURL string `json:"thumbnail_url"`
		}
		if resp.StatusCode == http.StatusOK && json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&meta) == nil {
			out["title"] = meta.Title
			out["authorName"] = meta.AuthorName
			out["thumbnailUrl"] = meta.ThumbnailURL
		}
		resp.Body.Close()
	}

	// Watch page scrape for duration; best-effort — omit when not found.
	if resp, err := videoMetaHTTPOnce.Get("https://www.youtube.com/watch?v=" + videoID); err == nil {
		if resp.StatusCode == http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
			if lm := lengthSecondsRe.FindSubmatch(body); lm != nil {
				if secs, err := strconv.Atoi(string(lm[1])); err == nil {
					out["durationSeconds"] = secs
				}
			}
		}
		resp.Body.Close()
	}

	if _, ok := out["title"]; !ok {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Video tidak ditemukan atau tidak publik", r)
		return
	}
	if videoMetaCount.Load() < 2048 {
		videoMetaCache.Store(videoID, cachedVideoMeta{data: out, exp: time.Now().Add(6 * time.Hour)})
		videoMetaCount.Add(1)
	}
	h.deps.WriteJSON(w, http.StatusOK, out)
}
