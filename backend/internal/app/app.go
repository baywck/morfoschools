package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"golang.org/x/crypto/argon2"
	"io"
	"log/slog"
	identitymodule "morfoschools/backend/internal/modules/identity"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Config holds application configuration.
type Config struct {
	Port        string
	AppEnv      string
	DBUrl       string
	Valkey      string
	NatsUrl     string
	R2Endpoint  string
	R2AccessKey string
	R2SecretKey string
	R2Bucket    string
	R2PublicURL string
}

// App is the main application container.
type App struct {
	cfg          Config
	logger       *slog.Logger
	db           *sql.DB
	loginLimiter *loginLimiter
}

// New creates a new App instance.
func New(cfg Config, logger *slog.Logger, db *sql.DB) (*App, error) {
	a := &App{
		cfg:          cfg,
		logger:       logger,
		db:           db,
		loginLimiter: newLoginLimiter(),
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
	a.registerBlueprintSlotAIRoutes(mux)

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
				corsMiddleware(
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

func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

func corsMiddleware(next http.Handler) http.Handler {
	allowed := map[string]bool{
		"http://localhost:1666": true,
		"http://127.0.0.1:1666": true,
		// Development fallback ports. Next.js can auto-select these when 1666 is already in use;
		// allowing them prevents browser-level CORS failures that look like backend outages.
		"http://localhost:3000": true,
		"http://127.0.0.1:3000": true,
		"http://localhost:3001": true,
		"http://127.0.0.1:3001": true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if allowed[origin] {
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

// AuthContext holds the authenticated user's context.
type AuthContext struct {
	UserID            string
	Email             string
	DisplayName       string
	IsPlatformAdmin   bool
	SessionID         string
	EffectiveTenantID *string
	Roles             []string
	Permissions       []string
}

const ctxKeyAuth contextKey = "auth"

func AuthFromContext(ctx context.Context) *AuthContext {
	if v, ok := ctx.Value(ctxKeyAuth).(*AuthContext); ok {
		return v
	}
	return nil
}

// --- Auth Routes ---

func (a *App) registerAuthRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/login", a.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", a.handleLogout)
	mux.HandleFunc("GET /api/v1/auth/me", a.handleMe)
}

// --- Login ---

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	if a.db == nil {
		writeErrorJSON(w, http.StatusServiceUnavailable, "service_unavailable", "Database not available", r)
		return
	}

	// Rate limiting
	ip := clientIP(r)
	if !a.loginLimiter.allow(ip) {
		writeErrorJSON(w, http.StatusTooManyRequests, "rate_limited", "Too many login attempts. Try again later.", r)
		return
	}

	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	// Validate
	fields := map[string]string{}
	if req.Email == "" {
		fields["email"] = "Email is required"
	}
	if req.Password == "" {
		fields["password"] = "Password is required"
	}
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}

	// Find user
	loginUser, err := identitymodule.LoadLoginUser(r.Context(), a.db, strings.ToLower(strings.TrimSpace(req.Email)))
	if err == sql.ErrNoRows {
		writeErrorJSON(w, http.StatusUnauthorized, "invalid_credentials", "Invalid email or password", r)
		return
	}
	if err != nil {
		a.logger.Error("login query failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "login_failed", "Login failed", r)
		return
	}

	userID := loginUser.UserID
	displayName := loginUser.DisplayName
	isPlatformAdmin := loginUser.IsPlatformAdmin
	// Verify password
	if !verifyPassword(req.Password, loginUser.PasswordHash) {
		writeErrorJSON(w, http.StatusUnauthorized, "invalid_credentials", "Invalid email or password", r)
		return
	}

	// Resolve default tenant (first primary membership)
	var effectiveTenantID *string
	if !isPlatformAdmin {
		tid, err := identitymodule.LoadPrimaryTenantID(r.Context(), a.db, userID)
		if err == nil {
			effectiveTenantID = &tid
		}
	}

	// Create session
	token := generateSessionToken()
	tokenHash := hashSessionToken(token)
	expiresAt := time.Now().Add(24 * time.Hour)

	err = identitymodule.CreateSession(r.Context(), a.db, userID, tokenHash, effectiveTenantID, ip, r.UserAgent(), expiresAt)
	if err != nil {
		a.logger.Error("create session failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "login_failed", "Login failed", r)
		return
	}

	// Generate CSRF token
	csrfToken := generateCSRFToken()

	// Set cookies
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   a.cfg.AppEnv != "development",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   86400,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "csrf_token",
		Value:    csrfToken,
		Path:     "/",
		HttpOnly: false, // JS needs to read this
		Secure:   a.cfg.AppEnv != "development",
		SameSite: http.SameSiteLaxMode,
		MaxAge:   86400,
	})

	// Audit
	a.audit(r.Context(), effectiveTenantID, userID, "auth.login", "session", "", r)

	writeJSON(w, http.StatusOK, map[string]any{
		"user": map[string]any{
			"id":              userID,
			"email":           req.Email,
			"displayName":     displayName,
			"isPlatformAdmin": isPlatformAdmin,
		},
		"csrfToken": csrfToken,
	})
}

// --- Logout ---

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("session")
	if err != nil || cookie.Value == "" {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
		return
	}

	tokenHash := hashSessionToken(cookie.Value)
	if a.db != nil {
		_ = identitymodule.DeleteSessionByTokenHash(r.Context(), a.db, tokenHash)
	}

	// Clear cookies
	http.SetCookie(w, &http.Cookie{
		Name:     "session",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "csrf_token",
		Value:    "",
		Path:     "/",
		HttpOnly: false,
		MaxAge:   -1,
	})

	writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
}

// --- Me ---

func (a *App) handleMe(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthenticated", "Not authenticated", r)
		return
	}

	var effectiveTenant any
	if auth.EffectiveTenantID != nil {
		var tenant struct {
			ID                        string   `json:"id"`
			Name                      string   `json:"name"`
			Code                      string   `json:"code"`
			LogoURL                   *string  `json:"logoUrl"`
			SchoolType                string   `json:"schoolType"`
			EnabledPhases             []string `json:"enabledPhases"`
			IncludeVocationalSubjects bool     `json:"includeVocationalSubjects"`
		}
		if row, err := identitymodule.LoadTenantSummary(r.Context(), a.db, *auth.EffectiveTenantID); err == nil {
			tenant.ID = row.ID
			tenant.Name = row.Name
			tenant.Code = row.Code
			tenant.LogoURL = row.LogoURL
			tenant.SchoolType = row.SchoolType
			tenant.EnabledPhases = tenancymodule.ParseDBTextArray(row.EnabledPhasesCSV)
			tenant.IncludeVocationalSubjects = row.IncludeVocationalSubjects
			effectiveTenant = tenant
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"user": map[string]any{
			"id":              auth.UserID,
			"email":           auth.Email,
			"displayName":     auth.DisplayName,
			"isPlatformAdmin": auth.IsPlatformAdmin,
		},
		"effectiveTenantId": auth.EffectiveTenantID,
		"effectiveTenant":   effectiveTenant,
		"roles":             auth.Roles,
		"permissions":       auth.Permissions,
	})
}

// --- Auth Middleware ---

func (a *App) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip auth for public endpoints
		if isPublicPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		cookie, err := r.Cookie("session")
		if err != nil || cookie.Value == "" {
			writeErrorJSON(w, http.StatusUnauthorized, "unauthenticated", "Not authenticated", r)
			return
		}

		tokenHash := hashSessionToken(cookie.Value)

		var auth AuthContext
		session, err := identitymodule.LoadSessionByTokenHash(r.Context(), a.db, tokenHash)
		if err == sql.ErrNoRows {
			writeErrorJSON(w, http.StatusUnauthorized, "session_expired", "Session expired or invalid", r)
			return
		}
		if err != nil {
			a.logger.Error("session lookup failed", "error", err)
			writeErrorJSON(w, http.StatusInternalServerError, "internal_error", "Internal error", r)
			return
		}

		auth.SessionID = session.SessionID
		auth.UserID = session.UserID
		auth.Email = session.Email
		auth.DisplayName = session.DisplayName
		auth.IsPlatformAdmin = session.IsPlatformAdmin
		if session.EffectiveTenantID.Valid {
			auth.EffectiveTenantID = &session.EffectiveTenantID.String
		}

		// Load roles and permissions
		auth.Roles, auth.Permissions, err = identitymodule.LoadRolesAndPermissions(r.Context(), a.db, auth.UserID, auth.EffectiveTenantID)
		if err != nil {
			a.logger.Error("load roles failed", "error", err)
		}

		ctx := context.WithValue(r.Context(), ctxKeyAuth, &auth)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// --- CSRF Middleware ---

func (a *App) csrfMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only check unsafe methods
		if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}

		// Skip for public paths
		if isPublicPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		// Login doesn't need CSRF (no session yet)
		if r.URL.Path == "/api/v1/auth/login" {
			next.ServeHTTP(w, r)
			return
		}

		csrfHeader := r.Header.Get("X-CSRF-Token")
		if csrfHeader == "" {
			writeErrorJSON(w, http.StatusForbidden, "csrf_missing", "CSRF token header missing", r)
			return
		}

		csrfCookie, err := r.Cookie("csrf_token")
		if err == nil && csrfCookie.Value != "" {
			if subtle.ConstantTimeCompare([]byte(csrfCookie.Value), []byte(csrfHeader)) != 1 {
				writeErrorJSON(w, http.StatusForbidden, "csrf_invalid", "CSRF token mismatch", r)
				return
			}
			next.ServeHTTP(w, r)
			return
		}

		next.ServeHTTP(w, r)
		return

		next.ServeHTTP(w, r)
	})
}

// --- Helpers ---

func isPublicPath(path string) bool {
	publicPaths := []string{"/healthz", "/readyz", "/api/v1/auth/login"}
	for _, p := range publicPaths {
		if path == p {
			return true
		}
	}
	return strings.HasPrefix(path, "/assets/") || strings.HasPrefix(path, "/uploads/")
}

func generateSessionToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func hashSessionToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func generateCSRFToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func verifyPassword(password, hash string) bool {
	// Parse argon2id hash: $argon2id$v=19$m=65536,t=1,p=4$<salt>$<hash>
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}

	saltHex := parts[4]
	expectedHashHex := parts[5]

	salt, err := hex.DecodeString(saltHex)
	if err != nil {
		return false
	}
	expectedHash, err := hex.DecodeString(expectedHashHex)
	if err != nil {
		return false
	}

	computed := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	return subtle.ConstantTimeCompare(computed, expectedHash) == 1
}

func hashPassword(password string) string {
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	hash := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=1,p=4$%s$%s",
		hex.EncodeToString(salt),
		hex.EncodeToString(hash),
	)
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	if xri := r.Header.Get("X-Real-IP"); xri != "" {
		return xri
	}
	parts := strings.Split(r.RemoteAddr, ":")
	if len(parts) > 0 {
		return parts[0]
	}
	return r.RemoteAddr
}

// --- Rate Limiter ---

type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: make(map[string][]time.Time)}
}

func (l *loginLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	window := 5 * time.Minute
	maxAttempts := 10

	// Clean old entries
	var recent []time.Time
	for _, t := range l.attempts[ip] {
		if now.Sub(t) < window {
			recent = append(recent, t)
		}
	}

	if len(recent) >= maxAttempts {
		l.attempts[ip] = recent
		return false
	}

	l.attempts[ip] = append(recent, now)
	return true
}

// --- Audit Helper ---

func (a *App) audit(ctx context.Context, tenantID *string, actorID, action, resourceType, resourceID string, r *http.Request) {
	if a.db == nil {
		return
	}
	_ = identitymodule.InsertAuditEvent(ctx, a.db, tenantID, actorID, action, resourceType, resourceID, clientIP(r), r.UserAgent(), RequestID(ctx))
}

// --- JSON Helpers ---

func writeErrorJSON(w http.ResponseWriter, status int, code, message string, r *http.Request) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"code":      code,
			"message":   message,
			"requestId": RequestID(r.Context()),
		},
	})
}

func writeValidationError(w http.ResponseWriter, fields map[string]string, r *http.Request) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
		"error": map[string]any{
			"code":      "validation_failed",
			"message":   "Validation failed",
			"fields":    fields,
			"requestId": RequestID(r.Context()),
		},
	})
}

func readJSON(r *http.Request, v any) error {
	if r.Body == nil {
		return fmt.Errorf("empty body")
	}
	defer r.Body.Close()
	dec := jsonDecoder(r.Body)
	return dec.Decode(v)
}

// RequirePermission checks if the authenticated user has the given permission.
// Returns true if authorized, false if it wrote a 403 response.
func (a *App) RequirePermission(w http.ResponseWriter, r *http.Request, permission string) bool {
	auth := AuthFromContext(r.Context())
	if auth == nil {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthenticated", "Not authenticated", r)
		return false
	}

	if identitymodule.HasPermission(auth.Permissions, permission) {
		return true
	}

	writeErrorJSON(w, http.StatusForbidden, "forbidden", "You do not have permission to perform this action", r)
	return false
}

// hasPermission is the non-HTTP predicate version of RequirePermission. It
// answers "does this auth context hold the given permission?" without
// emitting a response. Use this for branching logic (e.g. authors bypass
// gate-window enforcement).
func hasPermission(auth *AuthContext, permission string) bool {
	if auth == nil {
		return false
	}
	return identitymodule.HasPermission(auth.Permissions, permission)
}

// RequireEffectiveTenant checks if the request has an effective tenant context.
// Returns the tenant ID if present, empty string + 403 if not.
func (a *App) RequireEffectiveTenant(w http.ResponseWriter, r *http.Request) string {
	auth := AuthFromContext(r.Context())
	if auth == nil {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthenticated", "Not authenticated", r)
		return ""
	}

	if auth.EffectiveTenantID == nil || *auth.EffectiveTenantID == "" {
		writeErrorJSON(w, http.StatusForbidden, "tenant_required", "A tenant context is required for this action", r)
		return ""
	}

	return *auth.EffectiveTenantID
}

// RequireCSRF validates the CSRF token for the current request.
// Returns true if valid, false if it wrote a 403 response.
func (a *App) RequireCSRF(w http.ResponseWriter, r *http.Request) bool {
	// Only check unsafe methods
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}

	csrfCookie, err := r.Cookie("csrf_token")
	if err != nil || csrfCookie.Value == "" {
		writeErrorJSON(w, http.StatusForbidden, "csrf_missing", "CSRF token missing", r)
		return false
	}

	csrfHeader := r.Header.Get("X-CSRF-Token")
	if csrfHeader == "" || csrfHeader != csrfCookie.Value {
		writeErrorJSON(w, http.StatusForbidden, "csrf_invalid", "CSRF token invalid", r)
		return false
	}

	return true
}

// SwitchTenant allows a platform admin to switch effective tenant context.
func (a *App) SwitchTenant(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthenticated", "Not authenticated", r)
		return
	}

	if !auth.IsPlatformAdmin {
		writeErrorJSON(w, http.StatusForbidden, "forbidden", "Only platform admins can switch tenant", r)
		return
	}

	var req struct {
		TenantID string `json:"tenantId"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if strings.TrimSpace(req.TenantID) == "" {
		writeValidationError(w, map[string]string{"tenantId": "Tenant ID is required"}, r)
		return
	}

	// Verify tenant exists
	exists, err := identitymodule.ActiveTenantExists(r.Context(), a.db, req.TenantID)
	if err != nil || !exists {
		writeErrorJSON(w, http.StatusNotFound, "tenant_not_found", "Tenant not found", r)
		return
	}

	// Update session
	if err := identitymodule.SetSessionEffectiveTenant(r.Context(), a.db, auth.SessionID, req.TenantID); err != nil {
		a.logger.Error("switch tenant failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "switch_failed", "Failed to switch tenant", r)
		return
	}

	// Audit
	a.audit(r.Context(), &req.TenantID, auth.UserID, "tenant.switch", "session", auth.SessionID, r)

	writeJSON(w, http.StatusOK, map[string]any{
		"effectiveTenantId": req.TenantID,
	})
}
