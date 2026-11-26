package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Config holds application configuration.
type Config struct {
	Port               string
	AppEnv             string
	DBUrl              string
	Valkey             string
	NatsUrl            string
	R2Endpoint         string
	R2AccessKey        string
	R2SecretKey        string
	R2Bucket           string
	R2PublicURL        string
	CORSAllowedOrigins string
	// TrustedProxyCIDRs lists the networks that forwarded-for headers may be
	// believed from, comma-separated (e.g. "10.0.0.0/8,172.16.0.0/12").
	// Empty means no proxy is in front and the headers are ignored — see
	// App.clientIP.
	TrustedProxyCIDRs string
}

// App is the main application container.
type App struct {
	cfg           Config
	logger        *slog.Logger
	db            *sql.DB
	loginLimiter  *loginLimiter
	aiChatLimiter *aiChatLimiter
	// compressionSem bounds how many AI context-compression jobs run
	// concurrently in the background. It is a best-effort limiter: when full,
	// a turn skips compression and lets the next turn pick it up.
	compressionSem chan struct{}

	trustedProxyOnce sync.Once
	trustedProxies   []*net.IPNet
}

// New creates a new App instance.
func New(cfg Config, logger *slog.Logger, db *sql.DB) (*App, error) {
	a := &App{
		cfg:            cfg,
		logger:         logger,
		db:             db,
		loginLimiter:   newLoginLimiter(),
		aiChatLimiter:  newAIChatLimiter(),
		compressionSem: make(chan struct{}, aiCompressionConcurrency),
	}
	return a, nil
}

// Close releases resources.
func (a *App) Close() {}

// Handler returns the root HTTP handler with all routes and middleware.
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()

	// Health endpoints (public)
	mux.HandleFunc("GET /healthz", a.handleHealthz)
	mux.HandleFunc("GET /readyz", a.handleReadyz)

	// Auth routes
	a.registerAuthRoutes(mux)

	// Tenant switch
	mux.HandleFunc("POST /api/v1/tenants/switch", a.SwitchTenant)

	// Tenants
	a.registerTenantRoutes(mux)

	// Users
	a.registerUserRoutes(mux)

	// Profiles
	a.registerTeacherRoutes(mux)
	a.registerStudentRoutes(mux)
	a.registerStaffRoutes(mux)
	a.registerGuardianRoutes(mux)

	// Composite create (user + profile in one request)
	a.registerPeopleCompositeRoutes(mux)

	// Roles
	a.registerRoleRoutes(mux)

	// Academic
	a.registerSubjectRoutes(mux)
	a.registerCurriculumCPRoutes(mux)
	a.registerExamCurriculumContextRoutes(mux)
	a.registerClassSectionRoutes(mux)
	a.registerTeacherSubjectRoutes(mux)
	a.registerAcademicYearRoutes(mux)

	// Programs
	a.registerProgramRoutes(mux)
	a.registerCourseRoutes(mux)
	a.registerExamRoutes(mux)
	a.registerStudentExamRoutes(mux)
	a.registerExamSectionRoutes(mux)
	a.registerExamQuestionRoutes(mux)
	a.registerQuestionMoveRoutes(mux)
	a.registerCollaboratorRoutes(mux)
	a.registerStimuliRoutes(mux)
	a.registerBlueprintTemplateRoutes(mux)
	a.registerBlueprintSlotRoutes(mux)
	mux.HandleFunc("POST /api/v1/exams/{id}/blueprint/clone", a.handleCloneBlueprintToExam)
	mux.HandleFunc("POST /api/v1/exams/{id}/blueprint/export", a.handleExportExamBlueprintToTemplate)
	a.registerAIProviderSettingsRoutes(mux)
	a.registerAIChatRoutes(mux)

	return a.applyMiddleware(mux)
}

// --- Health Endpoints ---

func (a *App) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"service":   "morfoschools-api",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

func (a *App) handleReadyz(w http.ResponseWriter, r *http.Request) {
	checks := map[string]string{}
	ready := true

	// Database check
	if a.db != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		if err := a.db.PingContext(ctx); err != nil {
			checks["database"] = "unavailable"
			ready = false
		} else {
			checks["database"] = "ready"
		}
	} else {
		checks["database"] = "not_configured"
	}

	status := "ready"
	code := http.StatusOK
	if !ready {
		status = "degraded"
		code = http.StatusServiceUnavailable
	}

	payload := map[string]any{
		"status":    status,
		"service":   "morfoschools-api",
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	}
	for k, v := range checks {
		payload[k] = v
	}
	writeJSON(w, code, payload)
}

// --- Middleware ---

func (a *App) applyMiddleware(next http.Handler) http.Handler {
	// Order: requestID → recovery → securityHeaders → cors → csrf → auth → handler
	return requestIDMiddleware(
		recoveryMiddleware(a.logger)(
			securityHeadersMiddleware(
				a.corsMiddleware(
					a.csrfMiddleware(
						a.authMiddleware(next),
					),
				),
			),
		),
	)
}

func requestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-ID")
		if id == "" {
			id = generateRequestID()
		}
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), ctxKeyRequestID, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func recoveryMiddleware(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					if logger != nil {
						logger.Error("panic recovered", "panic", rec, "requestId", RequestID(r.Context()))
					}
					writeJSON(w, http.StatusInternalServerError, map[string]any{
						"error": map[string]any{
							"code":      "internal_error",
							"message":   "Internal server error",
							"requestId": RequestID(r.Context()),
						},
					})
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

func allowedCORSOrigins(cfg Config) map[string]bool {
	allowed := map[string]bool{}
	for _, origin := range strings.Split(cfg.CORSAllowedOrigins, ",") {
		origin = strings.TrimSpace(origin)
		if origin != "" {
			allowed[origin] = true
		}
	}
	if strings.EqualFold(cfg.AppEnv, "production") {
		return allowed
	}
	for _, origin := range []string{
		"http://localhost:1666",
		"http://127.0.0.1:1666",
		// Development fallback ports. Next.js can auto-select these when 1666 is already in use;
		// allowing them prevents browser-level CORS failures that look like backend outages.
		"http://localhost:3000",
		"http://127.0.0.1:3000",
		"http://localhost:3001",
		"http://127.0.0.1:3001",
	} {
		allowed[origin] = true
	}
	return allowed
}

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

func developmentCORSOriginAllowed(origin string) bool {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "http" {
		return false
	}
	port := u.Port()
	if port != "1666" && port != "3000" && port != "3001" {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	// Non-production browser access from LAN/Tailscale should work without
	// hardcoding each developer device IP. Production remains explicit-only.
	return ip.IsLoopback() || ip.IsPrivate() || isTailscaleCGNATIP(host)
}

func isTailscaleCGNATIP(host string) bool {
	addr, err := netip.ParseAddr(host)
	if err != nil || !addr.Is4() {
		return false
	}
	prefix, _ := netip.ParsePrefix("100.64.0.0/10")
	return prefix.Contains(addr)
}

func (a *App) corsMiddleware(next http.Handler) http.Handler {
	allowed := allowedCORSOrigins(a.cfg)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if allowed[origin] || (!strings.EqualFold(a.cfg.AppEnv, "production") && developmentCORSOriginAllowed(origin)) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Add("Vary", "Origin")
		}
		if r.Method == http.MethodOptions {
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Request-ID, X-Tenant-ID, X-CSRF-Token")
			w.Header().Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// --- Helpers ---

type contextKey string

const ctxKeyRequestID contextKey = "requestID"

func RequestID(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKeyRequestID).(string); ok {
		return v
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func jsonDecoder(r io.Reader) *json.Decoder {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	return dec
}

func generateRequestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "req-" + time.Now().Format("20060102150405")
	}
	return "req-" + hex.EncodeToString(b[:])
}
