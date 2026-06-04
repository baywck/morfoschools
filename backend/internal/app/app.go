package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/crypto/argon2"
	"io"
	"log/slog"
	blueprint "morfoschools/backend/internal/agents/blueprint"
	examagent "morfoschools/backend/internal/agents/exam"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	collabdomain "morfoschools/backend/internal/domain/collaboration"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	academicmodule "morfoschools/backend/internal/modules/academic"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	collabmodule "morfoschools/backend/internal/modules/collaboration"
	coursemodule "morfoschools/backend/internal/modules/courses"
	curriculummodule "morfoschools/backend/internal/modules/curriculum"
	examsmodule "morfoschools/backend/internal/modules/exams"
	identitymodule "morfoschools/backend/internal/modules/identity"
	peoplemodule "morfoschools/backend/internal/modules/people"
	programmodule "morfoschools/backend/internal/modules/programs"
	subjectsmodule "morfoschools/backend/internal/modules/subjects"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
	"morfoschools/backend/internal/platform/ai"
	"morfoschools/backend/internal/platform/httpx"
	"morfoschools/backend/internal/platform/secretbox"
	"morfoschools/backend/internal/platform/storage"
	"morfoschools/backend/internal/platform/textutil"
	"net/http"
	"os"
	"strconv"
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

func (a *App) registerAIChatRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/ai/chat", a.handleAIChat)
	mux.HandleFunc("POST /api/v1/ai/confirm", a.handleAgentConfirm)
	mux.HandleFunc("POST /api/v1/ai/cancel", a.handleAgentCancel)
	mux.HandleFunc("GET /api/v1/ai/sessions", a.handleListAISessions)
	mux.HandleFunc("GET /api/v1/ai/sessions/{id}/messages", a.handleGetAISessionMessages)
	mux.HandleFunc("DELETE /api/v1/ai/sessions/{id}", a.handleDeleteAISession)
}

type aiChatRequest struct {
	SessionID string `json:"sessionId"`
	Message   string `json:"message"`
	Shadow    struct {
		Route          string            `json:"route"`
		ActiveEntities map[string]string `json:"activeEntities"`
	} `json:"shadow"`
}

func (a *App) tryHandleBlueprintAgentDiscussion(w http.ResponseWriter, r *http.Request, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) bool {
	examID := orchestrator.ActiveExamID(req.Shadow.ActiveEntities)
	bpReq := blueprint.Request{
		TenantID:  tenantID,
		UserID:    userID,
		SessionID: sessionID,
		ExamID:    examID,
		Route:     req.Shadow.Route,
		Message:   req.Message,
		Shadow: blueprint.ShadowContext{
			Route:          req.Shadow.Route,
			ActiveEntities: req.Shadow.ActiveEntities,
		},
	}
	if !blueprint.CanHandle(bpReq) {
		return false
	}
	mode := blueprint.Classify(bpReq)
	if mode == blueprint.ModeConfirm {
		return false
	}
	agent := blueprint.New(blueprint.Deps{
		Policy: blueprint.DefaultPolicy,
		Store:  blueprintAgentStoreAdapter{app: a},
		LLM:    blueprintAgentLLMAdapter{app: a, tenantID: tenantID, userID: userID, roles: roles},
	})
	resp, err := agent.Handle(r.Context(), bpReq)
	if err != nil {
		a.logger.Error("blueprint agent failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_error", "AI service unavailable", r)
		return true
	}
	content, actions := blueprint.ExtractStructuredSuggestedActions(resp.Message.Content, blueprint.DefaultPolicy)
	sources := make([]orchestrator.SuggestedActionSource, 0, len(actions))
	for _, action := range actions {
		sources = append(sources, orchestrator.SuggestedActionSource{ID: action.ID, Label: action.Label, Type: action.Type, Message: action.Message})
	}
	outActions := orchestrator.SuggestedActionsFromSource(sources)
	_ = agentruntime.ExpirePendingBySession(r.Context(), a.db, sessionID)
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, resp.Tokens)
	_ = agentruntime.TouchSessionForTurn(r.Context(), a.db, sessionID)
	response := orchestrator.BlueprintAgentChatResponse(content, sessionID, resp.Tokens, outActions)
	if resp.Proposal != nil && resp.Proposal.ProposalID != "" {
		response["proposalId"] = resp.Proposal.ProposalID
		response["proposal"] = resp.Proposal
	}
	writeJSON(w, http.StatusOK, response)
	return true
}

func (a *App) resolveOrCreateSession(ctx context.Context, suppliedID, tenantID, userID, scopeKey string) (string, error) {
	// If the client does not supply a session id, always start a fresh
	// conversation. Do not resurrect the most recent scoped session here:
	// after the user clears chat history, frontend intentionally removes
	// its local session id, and reusing an older scoped session makes old
	// messages appear again after reload.
	return agentruntime.ResolveOrCreateSession(ctx, agentruntime.NewSQLStore(a.db), suppliedID, tenantID, userID, scopeKey)
}

func (a *App) handleAIChat(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req aiChatRequest
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	req.Message = orchestrator.NormalizeMessage(req.Message)
	if req.Message == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Message is required", r)
		return
	}
	tenantID := ""
	if auth.EffectiveTenantID != nil {
		tenantID = *auth.EffectiveTenantID
	}
	scopeKey := orchestrator.DeriveScopeKey(req.Shadow.ActiveEntities)
	sessionID, err := a.resolveOrCreateSession(r.Context(), req.SessionID, tenantID, auth.UserID, scopeKey)
	if err != nil {
		a.logger.Error("resolve ai session failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_error", "Could not create session", r)
		return
	}
	req.SessionID = sessionID
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleUser(), req.Message, orchestrator.ZeroTokenUsage())
	if a.tryConfirmLatestAgentProposalFromChat(w, r, tenantID, auth.UserID, sessionID, req.Message) {
		_ = agentruntime.TouchSessionForTurn(r.Context(), a.db, sessionID)
		return
	}
	if a.tryHandleBlueprintAgentDiscussion(w, r, tenantID, auth.UserID, auth.Roles, sessionID, req) {
		return
	}
	if a.tryCreateAgentProposalFromIntent(w, r, tenantID, auth.UserID, sessionID, req) {
		_ = agentruntime.TouchSessionForTurn(r.Context(), a.db, sessionID)
		return
	}
	content, suggestedActions, totalTokens, err := a.callDiscussionLLM(r.Context(), sessionID, tenantID, auth.UserID, auth.Roles, req.Shadow.ActiveEntities, req.Message)
	if err != nil {
		a.logger.Error("discussion llm failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_error", "AI service unavailable", r)
		return
	}
	// Reaching discussion means this turn was neither a confirm nor a new
	// proposal. Any still-pending proposal is now stale relative to the
	// ongoing conversation, so expire it. This prevents a later "simpan"
	// from silently confirming an unrelated proposal.
	_ = agentruntime.ExpirePendingBySession(r.Context(), a.db, sessionID)
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
	_ = agentruntime.TouchSessionForTurn(r.Context(), a.db, sessionID)
	writeJSON(w, http.StatusOK, orchestrator.DiscussionChatResponse(content, sessionID, totalTokens, suggestedActions))
}

func (a *App) callDiscussionLLM(ctx context.Context, sessionID, tenantID, userID string, roles []string, active map[string]string, userMessage string) (string, []orchestrator.SuggestedAction, int, error) {
	pack := a.buildAgentContextPack(ctx, tenantID, sessionID, active, userMessage)
	messages := []ai.Message{
		{Role: "system", Content: a.discussionSystemPrompt(ctx, tenantID, active)},
		{Role: "system", Content: "AgentContextPack JSON (gunakan sebagai memori kerja dan konteks nyata; jangan abaikan draft/keputusan sebelumnya): " + orchestrator.MustJSON(pack)},
	}
	for _, m := range pack.Recent {
		if len(pack.Blueprint.Slots) > 0 && m.Role == orchestrator.ChatMessageRoleAssistant() && orchestrator.IsStaleBlueprintContextClaim(m.Content) {
			continue
		}
		messages = append(messages, ai.Message{Role: m.Role, Content: m.Content})
	}
	messages = append(messages, ai.Message{Role: "system", Content: "Current AgentContextPack JSON di atas adalah sumber kebenaran terbaru dan mengalahkan recentMessages. Jika recentMessages berisi klaim lama seperti existingSlotCount=0, tidak punya akses langsung, data tidak termuat, atau meminta user menyalin slot, abaikan sebagai stale/invalid. Untuk slot kisi-kisi aktif, gunakan current AgentContextPack.blueprint.slots. Jika AgentContextPack.blueprintAudit.source='db', audit wajib berdasarkan blueprintAudit.topIssues karena itu hasil validasi DB deterministik; jangan mengklaim field valid/terisi jika audit DB menyatakan kosong/invalid."})
	if len(pack.Recent) == 0 || pack.Recent[len(pack.Recent)-1].Role != orchestrator.ChatMessageRoleUser() || !orchestrator.SameTrimmedMessage(pack.Recent[len(pack.Recent)-1].Content, userMessage) {
		messages = append(messages, ai.Message{Role: orchestrator.ChatMessageRoleUser(), Content: userMessage})
	}
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, Roles: roles, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return "", nil, 0, err
	}
	resp, err := a.callLLMWithProviderOptions(ctx, provider, messages, 0.35, 12000, nil)
	if err != nil {
		return "", nil, 0, err
	}
	if len(resp.Choices) == 0 || !orchestrator.HasLLMContent(resp.Choices[0].Message.Content) {
		return "", nil, resp.Usage.TotalTokens, orchestrator.EmptyLLMResponseError()
	}
	out := orchestrator.TrimmedLLMContent(resp.Choices[0].Message.Content)
	content, actions := orchestrator.ExtractStructuredSuggestedActions(out)
	if len(actions) == 0 {
		actions = orchestrator.ExtractSuggestedActions(content)
	}
	return content, actions, resp.Usage.TotalTokens, nil
}

func (a *App) discussionSystemPrompt(ctx context.Context, tenantID string, active map[string]string) string {
	input := orchestrator.DiscussionPromptInput{}
	if examID := orchestrator.ActiveExamID(active); examID != "" && a.db != nil {
		if ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID); err == nil {
			input = orchestrator.DiscussionPromptFromExamCurriculum(examID, orchestrator.ExamCurriculumInputFromModule(ctxResp))
		}
	}
	return orchestrator.BuildDiscussionSystemPrompt(input)
}

func (a *App) callLLM(ctx context.Context, messages []ai.Message) (*ai.Response, error) {
	provider, err := a.resolveAIProvider(ctx, nil, "")
	if err != nil {
		return nil, err
	}
	return a.callLLMWithProvider(ctx, provider, messages)
}

func (a *App) handleListAISessions(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}

	// Optional ?scope=exam:<uuid>|blueprint:<uuid>|global filter so the
	// chat panel can list only sessions relevant to the page the user
	// is on. Empty scope = all of this user's sessions.
	scope := orchestrator.ScopeQueryValue(r.URL.Query().Get("scope"))

	sessions, err := agentruntime.ListSessions(r.Context(), agentruntime.NewSQLStore(a.db), auth.UserID, scope)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load sessions", r)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": sessions})
}

// handleAICancel cancels a pending proposal
func (a *App) handleAICancel(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var req struct {
		ProposalID string `json:"proposalId"`
	}
	if err := readJSON(r, &req); err != nil || req.ProposalID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "proposalId is required", r)
		return
	}

	_ = agentruntime.CancelPendingActionForUser(r.Context(), a.db, req.ProposalID, auth.UserID)

	writeJSON(w, http.StatusOK, map[string]any{"status": "cancelled"})
}

// handleGetAISessionMessages returns messages for a session
func (a *App) handleGetAISessionMessages(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}

	sessionID := r.PathValue("id")
	if sessionID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Session ID is required", r)
		return
	}

	belongs, err := agentruntime.SessionBelongsToUser(r.Context(), agentruntime.NewSQLStore(a.db), sessionID, auth.UserID)
	if err != nil || !belongs {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Session not found", r)
		return
	}

	messages, err := agentruntime.LoadSessionMessages(r.Context(), agentruntime.NewSQLStore(a.db), sessionID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load messages", r)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": messages, "sessionId": sessionID})
}

// handleDeleteAISession hard-deletes a chat session owned by the
// caller. ON DELETE CASCADE on ai_messages, ai_pending_actions, and
// ai_task_states cleans up the conversation tree atomically. Used by
// the 'clear chat history' affordance in the AI panel: the user
// wants to start a fresh conversation without prior context bleeding
// into model prompts.
//
// Authorization: caller must own the session (user_id match). Other
// users' sessions — including admins — are 404'd silently to avoid
// leaking session existence.
func (a *App) handleDeleteAISession(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	sessionID := r.PathValue("id")
	if sessionID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Session ID is required", r)
		return
	}

	deleted, err := agentruntime.DeleteSessionForUser(r.Context(), a.db, sessionID, auth.UserID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed", "Could not delete session", r)
		return
	}
	if !deleted {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Session not found", r)
		return
	}

	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID != "" {
		a.audit(r.Context(), &tenantID, auth.UserID, "ai.session.delete", "ai_session", sessionID, r)
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted", "id": sessionID})
}

func (a *App) buildAgentContextPack(ctx context.Context, tenantID, sessionID string, active map[string]string, userMessage ...string) orchestrator.ContextPack {
	deps := orchestrator.ContextPackBuilderDeps{
		LoadScopedExam: a.examIDFromAgentSessionScope,
		LoadMemory: func(ctx context.Context, scopeKey string) orchestrator.SessionMemory {
			return orchestrator.LoadSessionMemory(ctx, agentruntime.NewSQLStore(a.db), tenantID, sessionID, scopeKey)
		},
		LoadRecent: func(ctx context.Context, sessionID string) []orchestrator.ContextMessage {
			return a.loadAgentRecentMessages(ctx, sessionID, 50, 8000)
		},
		LoadBlueprint:         a.loadAgentBlueprintContext,
		LoadBlueprintAudit:    a.auditAgentBlueprintSlots,
		LoadRequestedSlots:    a.loadRequestedBlueprintSlots,
		IsBlueprintAuditQuery: blueprint.IsAuditRequest,
		LoadExam: func(ctx context.Context, tenantID, examID string) (orchestrator.ContextExam, []string, bool) {
			ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
			if err != nil {
				return orchestrator.ContextExam{}, nil, false
			}
			return orchestrator.ContextExamFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(ctxResp)), ctxResp.Warnings, true
		},
	}
	return orchestrator.BuildContextPack(ctx, tenantID, sessionID, active, deps, userMessage...)
}

func (a *App) examIDFromAgentSessionScope(ctx context.Context, sessionID string) (string, string) {
	if a.db == nil || orchestrator.EmptyScopedSession(sessionID) {
		return "", ""
	}
	scopeKey, err := agentruntime.LoadSessionScopeKey(ctx, agentruntime.NewSQLStore(a.db), sessionID)
	if err != nil {
		return "", ""
	}
	examID, ok := orchestrator.ExamIDFromScopeKey(scopeKey)
	if !ok {
		return "", orchestrator.ScopeKeyOrGlobal(scopeKey)
	}
	return examID, orchestrator.ScopeKeyOrGlobal(scopeKey)
}

func (a *App) loadAgentRecentMessages(ctx context.Context, sessionID string, limit, maxChars int) []orchestrator.ContextMessage {
	if !orchestrator.HasSessionStore(sessionID, a.db != nil) {
		return nil
	}
	messages, err := agentruntime.LoadRecentMessages(ctx, agentruntime.NewSQLStore(a.db), sessionID, limit)
	if err != nil {
		return nil
	}
	inputs := make([]orchestrator.RecentMessageInput, 0, len(messages))
	for _, message := range messages {
		inputs = append(inputs, orchestrator.RecentMessageInput{Role: message.Role, Content: message.Content})
	}
	return orchestrator.ContextMessagesFromRuntimeMessages(inputs, maxChars, textutil.TruncateForPrompt)
}

func (a *App) loadRequestedBlueprintSlots(ctx context.Context, tenantID, examID, message string) []orchestrator.ContextSlotSummary {
	positions := blueprint.ExtractSlotPositions(message)
	if len(positions) == 0 || !orchestrator.HasExamContextStore(examID, a.db != nil) {
		return nil
	}
	out := make([]orchestrator.ContextSlotSummary, 0, len(positions))
	for _, position := range positions {
		slot, ok := a.loadAgentBlueprintSlotSummaryByPosition(ctx, tenantID, examID, position)
		if ok {
			out = append(out, slot)
		}
	}
	return out
}

func (a *App) loadAgentBlueprintSlotSummaryByPosition(ctx context.Context, tenantID, examID string, position int) (orchestrator.ContextSlotSummary, bool) {
	slot, ok := blueprintsmodule.LoadAgentContextSlotByPosition(ctx, a.db, tenantID, examID, position)
	if !ok {
		return orchestrator.EmptyContextSlotSummary(), false
	}
	return blueprintsmodule.ContextSlotSummaryFromAgentSlot(slot), true
}

func (a *App) loadAgentBlueprintContext(ctx context.Context, tenantID, examID string) orchestrator.ContextBlueprint {
	defer func() {
		if r := recover(); r != nil {
			a.logger.Error("loadAgentBlueprintContext recovered", "panic", r)
		}
	}()
	bp := orchestrator.EmptyContextBlueprint()
	if !orchestrator.HasExamContextStore(examID, a.db != nil) {
		return bp
	}
	loaded, err := blueprintsmodule.LoadAgentBlueprintContext(ctx, a.db, tenantID, examID)
	if err != nil {
		a.logger.Error("loadAgentBlueprintContext query failed", "tenantID", tenantID, "examID", examID, "error", err)
		return bp
	}
	return orchestrator.ContextBlueprintFromSource(orchestrator.BlueprintContextSource{
		ExistingSlotCount:      loaded.ExistingSlotCount,
		ByElement:              loaded.ByElement,
		ByCognitiveLevel:       loaded.ByCognitiveLevel,
		ByQuestionType:         loaded.ByQuestionType,
		Slots:                  blueprintsmodule.ContextSlotSummariesFromAgentSlots(loaded.Slots),
		RecentMaterials:        loaded.RecentMaterials,
		RecentIndicators:       loaded.RecentIndicators,
		PotentialDuplicateHint: loaded.PotentialDuplicateHint,
	})
}

type agentExamWorkflowExecutor struct {
	app *App
}

func (e agentExamWorkflowExecutor) ExecuteAgentCreateExam(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentCreateExam(ctx, tenantID, userID, args)
}

func (e agentExamWorkflowExecutor) ExecuteAgentEditExam(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentEditExam(ctx, tenantID, userID, args)
}

func (e agentExamWorkflowExecutor) ExecuteAgentCreateExamSection(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentCreateExamSection(ctx, tenantID, userID, args)
}

func (a *App) executeAgentWorkflow(ctx context.Context, tenantID, userID string, workflow orchestrator.Workflow, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	switch workflow {
	case orchestrator.WorkflowCreateExam, orchestrator.WorkflowEditExam, orchestrator.WorkflowCreateExamSection:
		result, handled, err := examsmodule.ExecuteAgentWorkflow(ctx, agentExamWorkflowExecutor{app: a}, tenantID, userID, workflow, args)
		if handled || err != nil {
			return result, err
		}
	case orchestrator.WorkflowCreateBlueprintSlots, orchestrator.WorkflowEditBlueprintSlot, orchestrator.WorkflowEditBlueprintSlots:
		result, handled, err := blueprintsmodule.ExecuteAgentWorkflow(ctx, a.blueprintAgentWorkflowService(), tenantID, userID, workflow, args)
		if handled || err != nil {
			return result, err
		}
	default:
		return orchestrator.WorkflowResult{}, orchestrator.UnsupportedWorkflowError(workflow)
	}
	return orchestrator.WorkflowResult{}, orchestrator.UnsupportedWorkflowError(workflow)
}

func (a *App) createAgentProposal(r *http.Request, tenantID, userID, sessionID string, workflow orchestrator.Workflow, args json.RawMessage, preview string) (string, error) {
	return agentruntime.CreateProposal(r.Context(), agentruntime.NewSQLStore(a.db), agentruntime.CreateProposalInput{TenantID: tenantID, UserID: userID, SessionID: sessionID, Workflow: string(workflow), Args: args, Preview: preview})
}

func (a *App) handleAgentConfirm(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req struct {
		ProposalID string `json:"proposalId"`
	}
	if err := readJSON(r, &req); err != nil || req.ProposalID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "proposalId is required", r)
		return
	}
	proposal, err := agentruntime.LoadProposalForUser(r.Context(), agentruntime.NewSQLStore(a.db), req.ProposalID, auth.UserID)
	if err == sql.ErrNoRows {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Proposal not found", r)
		return
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load proposal", r)
		return
	}
	if !orchestrator.ProposalIsPending(proposal.Status) {
		writeErrorJSON(w, http.StatusConflict, "already_processed", "This proposal has already been processed", r)
		return
	}
	if orchestrator.ProposalExpired(time.Now(), proposal.ExpiresAt) {
		_ = agentruntime.MarkExpired(r.Context(), a.db, req.ProposalID)
		writeErrorJSON(w, http.StatusGone, "expired", "This proposal has expired", r)
		return
	}
	result, err := a.executeAgentWorkflow(r.Context(), proposal.TenantID, auth.UserID, orchestrator.Workflow(proposal.Workflow), proposal.Args)
	if err != nil {
		b := orchestrator.ProposalExecutionErrorJSON(err)
		_ = agentruntime.MarkFailed(r.Context(), a.db, req.ProposalID, err.Error(), b)
		writeErrorJSON(w, http.StatusInternalServerError, "execution_failed", "Could not execute proposal", r)
		return
	}
	resultJSON := orchestrator.ProposalResultJSON(result)
	_ = agentruntime.MarkConfirmed(r.Context(), a.db, req.ProposalID, resultJSON)
	writeJSON(w, http.StatusOK, orchestrator.ProposalConfirmResult(result))
}

func (a *App) tryConfirmLatestAgentProposalFromChat(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID, message string) bool {
	if !orchestrator.IsProposalConfirmationMessage(message) {
		return false
	}
	proposal, err := agentruntime.LoadLatestPendingProposal(r.Context(), agentruntime.NewSQLStore(a.db), tenantID, userID, sessionID)
	if err == sql.ErrNoRows {
		return false
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load pending proposal", r)
		return true
	}
	if orchestrator.ProposalExpired(time.Now(), proposal.ExpiresAt) {
		_ = agentruntime.MarkExpired(r.Context(), a.db, proposal.ID)
		writeErrorJSON(w, http.StatusGone, "expired", "This proposal has expired", r)
		return true
	}
	if fields := a.pendingBlueprintCreateSlotsProposalFields(r, tenantID, userID, orchestrator.Workflow(proposal.Workflow), proposal.Args); orchestrator.HasProposalValidationFields(fields) {
		content := a.blueprintProposalValidationContent(r, tenantID, userID, fields)
		b := orchestrator.ProposalValidationJSON(fields)
		_ = agentruntime.MarkFailed(r.Context(), a.db, proposal.ID, orchestrator.ProposalValidationFailedReason(), b)
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.ProposalValidationChatResponse(content, sessionID, fields))
		return true
	}
	result, err := a.executeAgentWorkflow(r.Context(), tenantID, userID, orchestrator.Workflow(proposal.Workflow), proposal.Args)
	if err != nil {
		b := orchestrator.ProposalExecutionErrorJSON(err)
		_ = agentruntime.MarkFailed(r.Context(), a.db, proposal.ID, err.Error(), b)
		writeErrorJSON(w, http.StatusInternalServerError, "execution_failed", "Could not execute proposal", r)
		return true
	}
	resultJSON := orchestrator.ProposalResultJSON(result)
	_ = agentruntime.MarkConfirmed(r.Context(), a.db, proposal.ID, resultJSON)
	content := orchestrator.SummarizeProposalResult(result)
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
	writeJSON(w, http.StatusOK, orchestrator.ConfirmedProposalChatResponse(content, sessionID, result))
	return true
}

func (a *App) pendingBlueprintCreateSlotsProposalFields(r *http.Request, tenantID, userID string, workflow orchestrator.Workflow, raw json.RawMessage) map[string]string {
	return orchestrator.ValidatePendingProposalFields(workflow, raw, func(raw []byte) map[string]string {
		return a.blueprintAgentWorkflowService().ValidateCreateBlueprintSlotsRaw(r.Context(), tenantID, userID, raw)
	})
}

func (a *App) blueprintProposalValidationContent(r *http.Request, tenantID, userID string, fields map[string]string) string {
	msg := a.askLLMForMessage(r.Context(), tenantID, userID, orchestrator.ProposalValidationPrompt(), orchestrator.ProposalValidationUserContext(fields))
	return orchestrator.ProposalValidationMessageOrFallback(msg, fields)
}

func (a *App) handleAgentCancel(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req struct {
		ProposalID string `json:"proposalId"`
	}
	if err := readJSON(r, &req); err != nil || req.ProposalID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "proposalId is required", r)
		return
	}
	_ = agentruntime.CancelPendingForUser(r.Context(), a.db, req.ProposalID, auth.UserID)
	writeJSON(w, http.StatusOK, orchestrator.ProposalCancelResult())
}

func (a *App) extractAgentIntent(ctx context.Context, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) (orchestrator.IntentResponse, error) {
	prompt := orchestrator.BuildIntentExtractorPrompt(orchestrator.IntentExtractorPromptInput{
		SubjectsJSON:     a.agentSubjectCatalog(ctx, tenantID),
		ActiveEntities:   req.Shadow.ActiveEntities,
		AgentContextPack: orchestrator.MustJSON(a.buildAgentContextPack(ctx, tenantID, sessionID, req.Shadow.ActiveEntities, req.Message)),
	})
	messages := []ai.Message{{Role: "system", Content: prompt}, {Role: "user", Content: req.Message}}
	provider, providerErr := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, Roles: roles, EffectiveTenantID: &tenantID}, tenantID)
	if providerErr != nil {
		return orchestrator.IntentResponse{}, providerErr
	}
	resp, err := a.callLLMWithProvider(ctx, provider, messages)
	if err != nil {
		return orchestrator.IntentResponse{}, err
	}
	if len(resp.Choices) == 0 {
		return orchestrator.IntentResponse{}, orchestrator.EmptyIntentResponseError()
	}
	content := orchestrator.ExtractJSONObject(resp.Choices[0].Message.Content)
	var out orchestrator.IntentResponse
	if err := orchestrator.DecodeJSONBytes([]byte(content), &out); err != nil {
		return orchestrator.IntentResponse{}, err
	}
	if orchestrator.EmptyJSONArgsNeeded(out.Args) {
		out.Args = orchestrator.EmptyJSONArgs()
	}
	return out, nil
}

func (a *App) agentSubjectCatalog(ctx context.Context, tenantID string) string {
	rows, err := subjectsmodule.ListSubjectNames(ctx, subjectsmodule.NewSQLQueryer(a.db), tenantID, 50)
	if err != nil {
		return orchestrator.EmptySubjectCatalogJSON()
	}
	return orchestrator.SubjectCatalogJSON(rows)
}

func (a *App) tryCreateAgentProposalFromIntent(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID string, req aiChatRequest) bool {
	lower := orchestrator.LowerMessage(req.Message)

	if orchestrator.IsExamDeleteIntent(lower) {
		content := a.askLLMForErrorMessage(r.Context(), tenantID, userID, orchestrator.ExamDeleteDeniedSituation(), orchestrator.ExamDeleteDeniedFallback())
		if content == "" {
			content = orchestrator.ExamDeleteDeniedMessage()
		}
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.AssistantChatResponse(content, sessionID))
		return true
	}
	isBlueprintPage := orchestrator.IsBlueprintPage(req.Shadow.Route, req.Shadow.ActiveEntities)
	if isBlueprintPage && orchestrator.ContainsDeleteWord(lower) {
		content := orchestrator.BlueprintSlotDeleteDeniedMessage()
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.AssistantChatResponse(content, sessionID))
		return true
	}
	if isBlueprintPage && (orchestrator.ClassifyShortReply(lower) == "affirm" || blueprint.IsDraftSaveRequest(lower)) {
		return false
	}
	auth := AuthFromContext(r.Context())
	roles := []string{}
	if auth != nil {
		roles = auth.Roles
	}
	classification, classErr := a.classifyAgentTurn(r.Context(), tenantID, userID, roles, sessionID, req)
	if classErr != nil {
		a.logger.Error("agent turn classification failed", "error", classErr)
		if isBlueprintPage && blueprint.IsExplicitProposalFallbackCommand(lower) {
			return false
		}
		if !orchestrator.IsExamMutationCandidate(lower) {
			return false
		}
	} else if orchestrator.IsPlanRequestMode(classification.Mode) {
		return false
	} else if !orchestrator.IsProposalRequestMode(classification.Mode) {
		return false
	} else if orchestrator.Workflow(classification.Workflow) == "" && isBlueprintPage {
		return false
	} else if orchestrator.Workflow(classification.Workflow) == orchestrator.WorkflowCreateBlueprintSlots {
		return false
	} else if orchestrator.HasClassifierArgs(classification.Args) {
		intent := orchestrator.IntentFromClassification(classification.Workflow, classification.Args)
		return a.createAgentProposalFromIntentResponse(w, r, tenantID, userID, sessionID, req, intent)
	}
	intent, err := a.extractAgentIntent(r.Context(), tenantID, userID, roles, sessionID, req)
	if err != nil {
		if !orchestrator.ShouldFallbackToExamIntent(err, lower) {
			return false
		}
		if fallback, ok := examsmodule.BuildAgentFallbackCreateExamIntent(r.Context(), agentruntime.NewSQLStore(a.db), subjectsmodule.NewSQLQueryer(a.db), examsmodule.AgentFallbackIntentInput{TenantID: tenantID, SessionID: sessionID, Message: req.Message}); ok {
			intent = orchestrator.FallbackIntentResponse(fallback.Intent, fallback.Workflow, fallback.RawArgs)
		} else {
			return false
		}
	} else if orchestrator.ShouldReplaceDiscussionWithFallback(orchestrator.IntentResponseFromRaw(intent.Intent, intent.Workflow, intent.Args), lower, a.genericAgentCreateExamIntent(intent)) {
		if fallback, ok := examsmodule.BuildAgentFallbackCreateExamIntent(r.Context(), agentruntime.NewSQLStore(a.db), subjectsmodule.NewSQLQueryer(a.db), examsmodule.AgentFallbackIntentInput{TenantID: tenantID, SessionID: sessionID, Message: req.Message}); ok {
			intent = orchestrator.FallbackIntentResponse(fallback.Intent, fallback.Workflow, fallback.RawArgs)
		}
	}
	return a.createAgentProposalFromIntentResponse(w, r, tenantID, userID, sessionID, req, intent)
}

func (a *App) createAgentProposalFromIntentResponse(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID string, req aiChatRequest, intent orchestrator.IntentResponse) bool {
	workflow := orchestrator.WorkflowFromIntent(intent.Intent, intent.Workflow)
	if !orchestrator.IsExamProposalWorkflow(workflow) {
		return false
	}
	if orchestrator.IntentResponseHasMissingFields(orchestrator.IntentResponseFromMissingFields(intent.MissingFields)) {
		content := a.askLLMForErrorMessage(r.Context(), tenantID, userID, orchestrator.MissingFieldsSituation(), orchestrator.MissingFieldsDetail(intent.MissingFields))
		if content == "" {
			content = orchestrator.MissingFieldsMessage(intent.MissingFields)
		}
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.AssistantChatResponse(content, sessionID))
		return true
	}
	var cleanArgs []byte
	var preview string
	if workflow == orchestrator.WorkflowCreateExam {
		args, err := examagent.DecodeCreateArgs(intent.Args)
		if err != nil {
			return false
		}
		args.ExamType = orchestrator.NormalizeCreateExamType(args.ExamType)
		if fields := a.validateAgentCreateExamArgs(r.Context(), tenantID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = examagent.EncodeCreateArgs(args)
		preview = a.buildAgentCreateExamPreview(args)
	} else if workflow == orchestrator.WorkflowEditExam {
		args, err := examagent.DecodeEditArgs(intent.Args)
		if err != nil {
			return false
		}
		args.ExamID = orchestrator.NormalizeWorkflowEntityID(args.ExamID, orchestrator.ActiveExamEntityID(req.Shadow.ActiveEntities))
		if fields := a.validateAgentEditExamArgs(r.Context(), tenantID, userID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = examagent.EncodeEditArgs(args)
		preview = a.buildAgentEditExamPreview(r.Context(), tenantID, args)
	} else {
		args, err := examagent.DecodeCreateSectionArgs(intent.Args)
		if err != nil {
			return false
		}
		args.ExamID = orchestrator.NormalizeWorkflowEntityID(args.ExamID, orchestrator.ActiveExamEntityID(req.Shadow.ActiveEntities))
		if fields := a.validateAgentCreateExamSectionArgs(r.Context(), tenantID, userID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = examagent.EncodeCreateSectionArgs(args)
		preview = a.buildAgentCreateExamSectionPreview(r.Context(), tenantID, args)
	}
	proposalID, err := a.createAgentProposal(r, tenantID, userID, sessionID, workflow, cleanArgs, preview)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "proposal_failed", "Could not create proposal", r)
		return true
	}
	content := preview
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
	writeJSON(w, http.StatusOK, orchestrator.ProposalCreatedChatResponse(content, sessionID, proposalID, workflow, preview))
	return true
}

func (a *App) genericAgentCreateExamIntent(intent orchestrator.IntentResponse) bool {
	if intent.Intent != string(orchestrator.WorkflowCreateExam) && intent.Workflow != string(orchestrator.WorkflowCreateExam) {
		return false
	}
	args, err := examagent.DecodeGenericCreateArgs(intent.Args)
	if err != nil {
		return false
	}
	return orchestrator.IsGenericCreateExamIntent(intent.Intent, intent.Workflow, args.Title)
}

func (a *App) registerAIProviderSettingsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/ai/settings", a.handleGetMyAISettings)
	mux.HandleFunc("PUT /api/v1/ai/settings", a.handleSaveMyAISettings)
	mux.HandleFunc("PATCH /api/v1/ai/settings", a.handlePatchMyAISettings)
	mux.HandleFunc("GET /api/v1/ai/tenant-settings", a.handleGetTenantAISettings)
	mux.HandleFunc("PUT /api/v1/ai/tenant-settings", a.handleSaveTenantAISettings)
	mux.HandleFunc("PATCH /api/v1/ai/tenant-settings", a.handlePatchTenantAISettings)
	mux.HandleFunc("GET /api/v1/tenants/{id}/ai-settings", a.handleGetTenantAISettings)
	mux.HandleFunc("PUT /api/v1/tenants/{id}/ai-settings", a.handleSaveTenantAISettings)
	mux.HandleFunc("PATCH /api/v1/tenants/{id}/ai-settings", a.handlePatchTenantAISettings)
	mux.HandleFunc("GET /api/v1/ai/models", a.handleListAIModels)
}

func (a *App) handleGetMyAISettings(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	settings, err := a.loadUserAISettings(r.Context(), auth.UserID)
	if err != nil {
		a.logger.Error("load user ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_settings_failed", "Could not load AI settings", r)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handleSaveMyAISettings(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req agentruntime.ProviderSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	settings, fields, err := a.saveUserAISettings(r.Context(), auth, req)
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}
	if err != nil {
		a.logger.Error("save user ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_provider_check_failed", "Could not validate AI provider", r)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handlePatchMyAISettings(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if req.Enabled == nil {
		writeValidationError(w, map[string]string{"enabled": "Enabled is required"}, r)
		return
	}
	settings, err := agentruntime.PatchUserAISettingsEnabled(r.Context(), agentruntime.NewSQLStore(a.db), auth.UserID, *req.Enabled)
	if err != nil {
		a.logger.Error("patch user ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_settings_failed", "Could not update AI settings", r)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handleGetTenantAISettings(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "tenants:write") {
		return
	}
	tenantID := a.aiSettingsTenantID(r)
	if tenantID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "tenant_required", "Tenant is required", r)
		return
	}
	settings, err := a.loadTenantAISettings(r.Context(), tenantID)
	if err != nil {
		a.logger.Error("load tenant ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_settings_failed", "Could not load tenant AI settings", r)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handleSaveTenantAISettings(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "tenants:write") {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	auth := AuthFromContext(r.Context())
	tenantID := a.aiSettingsTenantID(r)
	if tenantID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "tenant_required", "Tenant is required", r)
		return
	}
	var req agentruntime.ProviderSettingsRequest
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	settings, fields, err := a.saveTenantAISettings(r.Context(), auth, tenantID, req)
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}
	if err != nil {
		a.logger.Error("save tenant ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_provider_check_failed", "Could not validate AI provider", r)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handlePatchTenantAISettings(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "tenants:write") {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	auth := AuthFromContext(r.Context())
	tenantID := a.aiSettingsTenantID(r)
	if tenantID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "tenant_required", "Tenant is required", r)
		return
	}
	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if req.Enabled == nil {
		writeValidationError(w, map[string]string{"enabled": "Enabled is required"}, r)
		return
	}
	settings, err := agentruntime.PatchTenantAISettingsEnabled(r.Context(), agentruntime.NewSQLStore(a.db), tenantID, auth.UserID, *req.Enabled)
	if err != nil {
		a.logger.Error("patch tenant ai settings failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "ai_settings_failed", "Could not update tenant AI settings", r)
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (a *App) handleListAIModels(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	tenantID := ""
	if auth.EffectiveTenantID != nil {
		tenantID = *auth.EffectiveTenantID
	}
	provider, err := a.resolveAIProvider(r.Context(), auth, tenantID)
	if err != nil {
		writeJSON(w, http.StatusOK, ai.DefaultEnvironmentProviderModels())
		return
	}
	models := provider.Models
	if len(models) == 0 && provider.DefaultModel != "" {
		models = []ai.ModelInfo{{ID: provider.DefaultModel}}
	}
	writeJSON(w, http.StatusOK, map[string]any{"scope": provider.Scope, "defaultModel": provider.DefaultModel, "models": models})
}

func (a *App) aiSettingsTenantID(r *http.Request) string {
	if id := strings.TrimSpace(r.PathValue("id")); id != "" {
		return id
	}
	if auth := AuthFromContext(r.Context()); auth != nil && auth.EffectiveTenantID != nil {
		return *auth.EffectiveTenantID
	}
	return ""
}

func (a *App) loadUserAISettings(ctx context.Context, userID string) (agentruntime.ProviderSettingsResponse, error) {
	return agentruntime.LoadUserAISettings(ctx, agentruntime.NewSQLStore(a.db), userID)
}

func (a *App) loadTenantAISettings(ctx context.Context, tenantID string) (agentruntime.ProviderSettingsResponse, error) {
	return agentruntime.LoadTenantAISettings(ctx, agentruntime.NewSQLStore(a.db), tenantID)
}

func (a *App) saveUserAISettings(ctx context.Context, auth *AuthContext, req agentruntime.ProviderSettingsRequest) (agentruntime.ProviderSettingsResponse, map[string]string, error) {
	tenantID := ""
	if auth.EffectiveTenantID != nil {
		tenantID = *auth.EffectiveTenantID
	}
	return agentruntime.SaveUserAISettings(ctx, agentruntime.NewSQLStore(a.db), agentruntime.SaveUserAISettingsInput{UserID: auth.UserID, EffectiveTenantID: tenantID, Request: req, Encrypt: a.encryptAIKey, Decrypt: a.decryptAIKey, FetchModels: ai.FetchModels})
}

func (a *App) saveTenantAISettings(ctx context.Context, auth *AuthContext, tenantID string, req agentruntime.ProviderSettingsRequest) (agentruntime.ProviderSettingsResponse, map[string]string, error) {
	return agentruntime.SaveTenantAISettings(ctx, agentruntime.NewSQLStore(a.db), agentruntime.SaveTenantAISettingsInput{TenantID: tenantID, UserID: auth.UserID, Request: req, Encrypt: a.encryptAIKey, Decrypt: a.decryptAIKey, FetchModels: ai.FetchModels})
}

func (a *App) resolveAIProvider(ctx context.Context, auth *AuthContext, tenantID string) (ai.Provider, error) {
	if auth != nil && auth.UserID != "" {
		if provider, ok := agentruntime.ResolveUserAIProvider(ctx, agentruntime.NewSQLStore(a.db), auth.UserID, a.decryptAIKey); ok {
			return provider, nil
		}
	}
	if tenantID != "" && auth != nil {
		if provider, ok := agentruntime.ResolveTenantAIProvider(ctx, agentruntime.NewSQLStore(a.db), tenantID, auth.Roles, a.decryptAIKey); ok {
			return provider, nil
		}
	}
	return ai.ResolveEnvironmentProvider()
}

func (a *App) callLLMWithProvider(ctx context.Context, provider ai.Provider, messages []ai.Message) (*ai.Response, error) {
	return ai.Chat(ctx, provider, messages)
}

func (a *App) callLLMWithProviderOptions(ctx context.Context, provider ai.Provider, messages []ai.Message, temperature float64, maxTokens int, extra map[string]any) (*ai.Response, error) {
	return ai.ChatWithOptions(ctx, provider, messages, temperature, maxTokens, extra)
}

func (a *App) encryptAIKey(plain string) (string, error) {
	return secretbox.Encrypt(plain, a.aiEncryptionKey())
}

func (a *App) decryptAIKey(encoded string) (string, error) {
	return secretbox.Decrypt(encoded, a.aiEncryptionKey())
}

func (a *App) aiEncryptionKey() [32]byte {
	seed := os.Getenv("AI_SETTINGS_ENCRYPTION_KEY")
	if seed == "" {
		seed = os.Getenv("AI_API_KEY")
	}
	if seed == "" {
		seed = "morfoschools-development-ai-settings-key"
	}
	return secretbox.KeyFromSeed(seed)
}

// From blueprint_agent_audit_store.go
func (a *App) auditAgentBlueprintSlots(ctx context.Context, tenantID, examID string) orchestrator.ContextBlueprintAudit {
	audit := orchestrator.ContextBlueprintAudit{Source: "db", TopIssues: []orchestrator.ContextBlueprintIssue{}}
	if !orchestrator.HasExamContextStore(examID, a.db != nil) {
		return audit
	}
	validElements := map[string]bool{}
	if ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID); err == nil {
		for _, el := range ctxResp.Elements {
			name := orchestrator.NormalizeLookupKey(el.Name)
			if name != "" {
				validElements[name] = true
			}
		}
	}
	loaded := blueprintsmodule.AuditAgentBlueprintSlots(ctx, a.db, tenantID, examID, validElements)
	audit.TotalSlots = loaded.TotalSlots
	for _, issue := range loaded.TopIssues {
		audit.TopIssues = append(audit.TopIssues, orchestrator.ContextBlueprintIssueFromSource(orchestrator.BlueprintAuditIssueSource{
			Severity: issue.Severity, Code: issue.Code, Field: issue.Field, Positions: issue.Positions, Message: issue.Message,
		}))
	}
	return audit
}

// From agent_turn_classifier.go
func (a *App) classifyAgentTurn(ctx context.Context, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) (orchestrator.TurnClassification, error) {
	prompt := a.agentTurnClassifierPrompt(ctx, tenantID, sessionID, req)
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, Roles: roles, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return orchestrator.TurnClassification{}, err
	}
	resp, err := a.callLLMWithProviderOptions(ctx, provider, []ai.Message{{Role: "system", Content: prompt}, {Role: "user", Content: req.Message}}, 0.1, 900, orchestrator.ClassifierResponseFormatOption())
	if err != nil {
		return orchestrator.TurnClassification{}, err
	}
	if len(resp.Choices) == 0 {
		return orchestrator.TurnClassification{}, orchestrator.EmptyClassifierResponseError()
	}
	return orchestrator.ParseTurnClassification(resp.Choices[0].Message.Content)
}

func (a *App) agentTurnClassifierPrompt(ctx context.Context, tenantID, sessionID string, req aiChatRequest) string {
	input := orchestrator.ClassifierPromptInput{
		Route:            req.Shadow.Route,
		ActiveEntities:   req.Shadow.ActiveEntities,
		AgentContextPack: orchestrator.MustJSON(a.buildAgentContextPack(ctx, tenantID, sessionID, req.Shadow.ActiveEntities, req.Message)),
	}
	if examID := orchestrator.ActiveExamID(req.Shadow.ActiveEntities); examID != "" {
		ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
		if err == nil {
			input = orchestrator.ClassifierPromptInputWithExamCurriculum(input, orchestrator.ExamCurriculumInputFromModule(ctxResp))
		}
	}
	return orchestrator.BuildTurnClassifierPrompt(input)
}

// From agent_llm_helpers.go
// askLLMForMessage is a lightweight LLM call for generating short contextual messages.
// Used when backend needs to communicate with user but must NOT author the message itself.
// Returns the LLM-generated message or a minimal fallback if LLM fails.
func (a *App) askLLMForMessage(ctx context.Context, tenantID, userID, prompt, userContext string) string {
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return ""
	}
	messages := []ai.Message{
		{Role: "system", Content: prompt},
		{Role: "user", Content: userContext},
	}
	resp, err := a.callLLMWithProviderOptions(ctx, provider, messages, 0.3, 500, nil)
	if err != nil || len(resp.Choices) == 0 {
		return ""
	}
	out := orchestrator.TrimmedLLMContent(resp.Choices[0].Message.Content)
	if out == "" {
		return ""
	}
	return out
}

// askLLMForErrorMessage generates a user-facing error/helpful message when an operation fails.
func (a *App) askLLMForErrorMessage(ctx context.Context, tenantID, userID, situation, detail string) string {
	msg := a.askLLMForMessage(ctx, tenantID, userID, orchestrator.ErrorMessagePrompt(), orchestrator.ErrorMessageUserContext(situation, detail))
	if msg == "" {
		return orchestrator.EmptyLLMMessageFallback(orchestrator.ErrorMessageFallback(situation))
	}
	return msg
}

func (a *App) validateAgentCreateExamArgs(ctx context.Context, tenantID string, args examagent.CreateArgs) map[string]string {
	return examagent.ValidateCreateArgs(ctx, a.db, tenantID, args, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	})
}

func validAgentExamType(v string) bool {
	return examagent.ValidExamType(v)
}

func (a *App) buildAgentCreateExamPreview(args examagent.CreateArgs) string {
	return examagent.BuildCreatePreview(args)
}

func (a *App) executeAgentCreateExam(ctx context.Context, tenantID, userID string, raw json.RawMessage) (orchestrator.WorkflowResult, error) {
	var args examagent.CreateArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	created, err := examagent.ExecuteCreate(ctx, a.db, a.db, tenantID, userID, args)
	if err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowCreateExam, Data: map[string]any{
		"examId":           created.ExamID,
		"defaultSectionId": created.DefaultSectionID,
		"blueprintId":      created.BlueprintID,
		"usesKisiKisi":     created.UsesKisiKisi,
		"status":           "draft",
		"redirectUrl":      "/app/exams/" + created.ExamID,
	}}, nil
}

func (a *App) validateAgentEditExamArgs(ctx context.Context, tenantID, userID string, args examagent.EditArgs) map[string]string {
	return examagent.ValidateEditArgs(ctx, a.db, tenantID, userID, args, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	})
}

func agentEditExamHasChanges(args examagent.EditArgs) bool {
	return examagent.EditHasChanges(args)
}

func (a *App) buildAgentEditExamPreview(ctx context.Context, tenantID string, args examagent.EditArgs) string {
	return examagent.BuildEditPreview(ctx, a.db, tenantID, args)
}

func (a *App) executeAgentEditExam(ctx context.Context, tenantID, userID string, raw json.RawMessage) (orchestrator.WorkflowResult, error) {
	var args examagent.EditArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	result, err := examagent.ExecuteEdit(ctx, a.db, a.db, tenantID, userID, args)
	if err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowEditExam, Data: map[string]any{"examId": result.ExamID, "status": "updated", "blueprintId": result.BlueprintID}}, nil
}

func (a *App) validateAgentCreateExamSectionArgs(ctx context.Context, tenantID, userID string, args examagent.CreateSectionArgs) map[string]string {
	return examagent.ValidateCreateSectionArgs(ctx, tenantID, userID, args, a.agentCanWriteExam)
}

func (a *App) buildAgentCreateExamSectionPreview(ctx context.Context, tenantID string, args examagent.CreateSectionArgs) string {
	return examagent.BuildCreateSectionPreview(ctx, a.db, tenantID, args)
}

func (a *App) agentCanWriteExam(ctx context.Context, tenantID, userID, examID string) bool {
	auth := &AuthContext{EffectiveTenantID: &tenantID, UserID: userID}
	access, err := a.resolveExamAccess(ctx, tenantID, auth, examID)
	return err == nil && access.CanWrite
}

func (a *App) executeAgentCreateExamSection(ctx context.Context, tenantID, userID string, raw json.RawMessage) (orchestrator.WorkflowResult, error) {
	var args examagent.CreateSectionArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	result, err := examagent.ExecuteCreateSection(ctx, a.db, tenantID, userID, args, a.agentCanWriteExam)
	if err != nil {
		return orchestrator.WorkflowResult{}, err
	}
	return orchestrator.WorkflowResult{Workflow: orchestrator.WorkflowCreateExamSection, Data: map[string]any{
		"examId":      result.ExamID,
		"sectionId":   result.SectionID,
		"title":       result.Title,
		"status":      "created",
		"redirectUrl": fmt.Sprintf("/app/exams/%s", result.ExamID),
	}}, nil
}

// From blueprint_agent_workflow_service.go
func (a *App) blueprintAgentWorkflowService() blueprintsmodule.AgentWorkflowService {
	return blueprintsmodule.AgentWorkflowService{
		DB: a.db,
		CanWriteExam: func(ctx context.Context, tenantID, userID, examID string) bool {
			return a.agentCanWriteExam(ctx, tenantID, userID, examID)
		},
		ValidateSlot: func(ctx context.Context, tenantID string, payload blueprintdomain.SlotPayload) map[string]string {
			return blueprintsmodule.ValidateTenantKisiKisiPayload(ctx, a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, payload)
		},
	}
}

func toBlueprintModuleCreateSlotsArgs(args agentCreateBlueprintSlotsArgs) blueprintsmodule.AgentCreateBlueprintSlotsArgs {
	return blueprintsmodule.AgentCreateBlueprintSlotsArgs{
		ExamID:      args.ExamID,
		Topic:       args.Topic,
		Slots:       args.Slots,
		Warnings:    args.Warnings,
		CPStatus:    args.CPStatus,
		CPSource:    args.CPSource,
		Confirmable: args.Confirmable,
	}
}

func fromBlueprintModuleCreateSlotsArgs(args blueprintsmodule.AgentCreateBlueprintSlotsArgs) agentCreateBlueprintSlotsArgs {
	return agentCreateBlueprintSlotsArgs{
		ExamID:      args.ExamID,
		Topic:       args.Topic,
		Slots:       args.Slots,
		Warnings:    args.Warnings,
		CPStatus:    args.CPStatus,
		CPSource:    args.CPSource,
		Confirmable: args.Confirmable,
	}
}

func toBlueprintModuleEditSlotArgs(args agentEditBlueprintSlotArgs) blueprintsmodule.AgentEditBlueprintSlotArgs {
	return blueprintsmodule.AgentEditBlueprintSlotArgs{
		SlotID:      args.SlotID,
		Instruction: args.Instruction,
		Before:      toDomainSlotPayload(args.Before),
		After:       toDomainSlotPayload(args.After),
	}
}

type blueprintAgentStoreAdapter struct {
	app *App
}

func (s blueprintAgentStoreAdapter) LoadContext(ctx context.Context, req blueprint.Request) (blueprint.Context, error) {
	pack := s.app.buildAgentContextPack(ctx, req.TenantID, req.SessionID, map[string]string{"examId": req.ExamID}, req.Message)
	bpCtx := orchestrator.BlueprintAgentContextFromPack(pack)
	if req.ExamID != "" {
		if curr, err := s.app.ensureExamCurriculumContext(ctx, req.TenantID, req.ExamID); err == nil {
			bpCtx.Curriculum = orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(curr))
		}
	}
	return bpCtx, nil
}

func (s blueprintAgentStoreAdapter) LoadAuditFacts(ctx context.Context, tenantID, examID string) (blueprint.AuditFacts, error) {
	return orchestrator.BlueprintAuditFactsFromContext(s.app.auditAgentBlueprintSlots(ctx, tenantID, examID)), nil
}

func (s blueprintAgentStoreAdapter) LoadDraftLedger(ctx context.Context, sessionID, examID string) (blueprint.DraftLedger, error) {
	mem := orchestrator.LoadSessionMemory(ctx, agentruntime.NewSQLStore(s.app.db), "", sessionID, blueprint.DraftLedgerScopeKey(examID))
	return blueprint.EnsureDraftLedgerVersion(mem.BlueprintDraftLedger), nil
}

func (s blueprintAgentStoreAdapter) LoadSlotsByPosition(ctx context.Context, tenantID, examID string, positions []int) ([]blueprint.SlotSummary, error) {
	rows, err := blueprintsmodule.LoadAgentSlotPayloadsByPosition(ctx, s.app.db, tenantID, examID, positions)
	if err != nil {
		return nil, err
	}
	return blueprint.SlotSummariesFromPayloads(rows, func(row blueprintsmodule.AgentSlotPayloadRow) blueprint.SlotSummary {
		return slotPayloadSummary(row.ID, row.Position, fromDomainSlotPayload(row.Payload))
	}), nil
}

func (s blueprintAgentStoreAdapter) BuildSlotEdits(ctx context.Context, req blueprint.Request, slots []blueprint.SlotSummary) ([]blueprint.SlotEdit, error) {
	return blueprint.SlotEditsFromSlots(slots, func(slot blueprint.SlotSummary) (blueprint.SlotEdit, error) {
		before := slotPayloadFromSummary(slot)
		after, handled := s.app.buildDeterministicBlueprintSlotRepair(ctx, req.TenantID, req.ExamID, req.Message, before)
		var err error
		if !handled {
			after, err = s.app.generateBlueprintSlotEditDraft(ctx, req.TenantID, req.UserID, slot.ID, req.Message, before)
		}
		if err != nil {
			return blueprint.SlotEdit{}, err
		}
		merged := fromDomainSlotPayload(blueprintdomain.MergeSlotPayload(toDomainSlotPayload(before), toDomainSlotPayload(after)))
		merged = s.app.repairBlueprintSlotEditPayload(ctx, req.TenantID, req.ExamID, merged)
		if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(ctx, s.app.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
			return tenancymodule.LoadTenantEducationProfile(ctx, s.app.db, tenantID)
		}, req.TenantID, toDomainSlotPayload(merged)); len(errs) > 0 {
			return blueprint.SlotEdit{}, orchestrator.InvalidBlueprintSlotEditError(orchestrator.MustJSON(errs))
		}
		diff := orchestrator.BuildSlotEditDiff(slotPayloadComparableInputFromApp(before), slotPayloadComparableInputFromApp(merged))
		return blueprint.NewSlotEdit(slot.ID, slot, blueprintDraftFromSlotPayload(slot.Position, merged), orchestrator.BlueprintDiffsFromSlotEditDiff(diff)), nil
	})
}

func (s blueprintAgentStoreAdapter) SaveDraftEntry(ctx context.Context, entry blueprint.DraftEntry) error {
	if entry.SessionID == "" {
		return nil
	}
	scopeKey := blueprint.DraftLedgerScopeKey(entry.ExamID)
	mem := orchestrator.LoadSessionMemory(ctx, agentruntime.NewSQLStore(s.app.db), "", entry.SessionID, scopeKey)
	mem.BlueprintDraftLedger = blueprint.AppendDraftEntryWithDefaultLimit(mem.BlueprintDraftLedger, entry)
	orchestrator.SaveSessionMemory(ctx, s.app.db, "", entry.SessionID, scopeKey, mem)
	return nil
}

func (s blueprintAgentStoreAdapter) CreateProposal(ctx context.Context, req blueprint.Request, plan blueprint.ProposalPlan) (blueprint.ProposalRef, error) {
	if err := blueprint.ValidateCreateOrEditProposalPlan(plan); err != nil {
		return blueprint.ProposalRef{}, err
	}
	if blueprint.IsEditProposalWorkflow(plan.Workflow) {
		return s.createEditBlueprintSlotsProposal(ctx, req, plan)
	}
	if !blueprint.IsCreateProposalWorkflow(plan.Workflow) {
		return blueprint.ProposalRef{}, orchestrator.UnwiredBlueprintProposalWorkflowError(plan.Workflow)
	}
	topic, confirmable, slots := blueprint.NewCreateSlotsProposalArgs(req.ExamID, plan.Slots, orchestrator.BlueprintSlotDraftsFromAgentSlots)
	args := agentCreateBlueprintSlotsArgs{ExamID: req.ExamID, Topic: topic, Slots: slots, Confirmable: confirmable}
	return blueprint.CreateSlotsProposal(ctx, blueprint.CreateSlotsProposalInput[agentCreateBlueprintSlotsArgs]{Request: req, Plan: plan, InitialArgs: args}, s.createSlotsProposalDeps(req))
}

func (s blueprintAgentStoreAdapter) createSlotsProposalDeps(req blueprint.Request) blueprint.CreateSlotsProposalDeps[agentCreateBlueprintSlotsArgs] {
	service := s.app.blueprintAgentWorkflowService()
	return blueprint.CreateSlotsProposalDeps[agentCreateBlueprintSlotsArgs]{
		Workflow: string(orchestrator.WorkflowCreateBlueprintSlots),
		ApplyCurriculum: func(ctx context.Context, args agentCreateBlueprintSlotsArgs) (agentCreateBlueprintSlotsArgs, error) {
			if curr, err := s.app.ensureExamCurriculumContext(ctx, req.TenantID, req.ExamID); err == nil {
				args.Slots = blueprint.RepairLegacySlotDrafts(args.Slots, orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(curr)))
				args = blueprint.ApplyCreateSlotsCurriculum(args, curr.Status, curr.Source, curr.Warnings, func(args agentCreateBlueprintSlotsArgs, status, source string, warnings []string) agentCreateBlueprintSlotsArgs {
					args.CPStatus = status
					args.CPSource = source
					args.Warnings = append(args.Warnings, warnings...)
					return args
				})
			}
			return args, nil
		},
		Prepare: func(ctx context.Context, args agentCreateBlueprintSlotsArgs) (agentCreateBlueprintSlotsArgs, map[string]string, error) {
			moduleArgs := service.AppendCreateBlueprintSlotQualityWarnings(toBlueprintModuleCreateSlotsArgs(args))
			fields := service.ValidateCreateBlueprintSlots(ctx, req.TenantID, req.UserID, moduleArgs)
			return fromBlueprintModuleCreateSlotsArgs(moduleArgs), fields, nil
		},
		Encode: func(args agentCreateBlueprintSlotsArgs) ([]byte, error) {
			return blueprintsmodule.EncodeAgentCreateBlueprintSlotsArgs(toBlueprintModuleCreateSlotsArgs(args))
		},
		Preview: func(ctx context.Context, args agentCreateBlueprintSlotsArgs) string {
			return service.BuildCreateBlueprintSlotsPreview(ctx, req.TenantID, toBlueprintModuleCreateSlotsArgs(args))
		},
		Persist: s.persistBlueprintProposal,
		InvalidFields: func(fields map[string]string) error {
			return orchestrator.InvalidBlueprintProposalError(orchestrator.MustJSON(fields))
		},
	}
}

type blueprintAgentLLMAdapter struct {
	app      *App
	tenantID string
	userID   string
	roles    []string
}

func (l blueprintAgentLLMAdapter) Complete(ctx context.Context, req blueprint.LLMRequest) (blueprint.LLMResponse, error) {
	provider, err := l.app.resolveAIProvider(ctx, &AuthContext{UserID: l.userID, Roles: l.roles, EffectiveTenantID: &l.tenantID}, l.tenantID)
	if err != nil {
		return blueprint.LLMResponse{}, err
	}
	messages := blueprint.LLMMessages(req)
	temperature, maxTokens, extra := blueprint.TextCompletionOptions()
	resp, err := l.app.callLLMWithProviderOptions(ctx, provider, messages, temperature, maxTokens, extra)
	if err != nil {
		return blueprint.LLMResponse{}, err
	}
	llmResp, ok := blueprint.LLMResponseFromAI(resp)
	if !ok {
		return blueprint.LLMResponse{}, orchestrator.EmptyLLMResponseError()
	}
	return llmResp, nil
}

func (l blueprintAgentLLMAdapter) CompleteJSON(ctx context.Context, req blueprint.LLMRequest, out any) error {
	provider, err := l.app.resolveAIProvider(ctx, &AuthContext{UserID: l.userID, Roles: l.roles, EffectiveTenantID: &l.tenantID}, l.tenantID)
	if err != nil {
		return err
	}
	messages := blueprint.LLMMessages(req)
	temperature, maxTokens, extra := blueprint.JSONCompletionOptions()
	resp, err := l.app.callLLMWithProviderOptions(ctx, provider, messages, temperature, maxTokens, extra)
	if err != nil {
		return err
	}
	content, ok := blueprint.LLMJSONContentFromAI(resp)
	if !ok {
		return orchestrator.EmptyLLMResponseError()
	}
	return json.Unmarshal([]byte(content), out)
}

func (s blueprintAgentStoreAdapter) createEditBlueprintSlotsProposal(ctx context.Context, req blueprint.Request, plan blueprint.ProposalPlan) (blueprint.ProposalRef, error) {
	editItems := blueprint.BuildEditProposalItems(plan.Items, req.Message, func(item blueprint.SlotEdit, instruction string) agentEditBlueprintSlotArgs {
		return agentEditBlueprintSlotArgs{SlotID: item.SlotID, Instruction: instruction, Before: slotPayloadFromSummary(item.Before), After: slotPayloadFromDraft(item.After)}
	}, func(slotID string) []string {
		return blueprintsmodule.BlueprintSlotEditWarnings(ctx, s.app.db, slotID)
	})
	items, previews := blueprint.SplitEditProposalArgs(editItems)
	moduleItems := make([]blueprintsmodule.AgentEditBlueprintSlotArgs, 0, len(items))
	for _, item := range items {
		moduleItems = append(moduleItems, toBlueprintModuleEditSlotArgs(item))
	}
	preview := blueprint.BuildEditProposalPreview(previews)
	return blueprint.EditSlotsProposal(ctx, blueprint.EditSlotsProposalInput[blueprintsmodule.AgentEditBlueprintSlotArgs]{Request: req, Plan: plan, Items: moduleItems, Preview: preview}, s.editSlotsProposalDeps())
}

func (s blueprintAgentStoreAdapter) editSlotsProposalDeps() blueprint.EditSlotsProposalDeps[blueprintsmodule.AgentEditBlueprintSlotArgs] {
	return blueprint.EditSlotsProposalDeps[blueprintsmodule.AgentEditBlueprintSlotArgs]{
		Workflow: func(items []blueprintsmodule.AgentEditBlueprintSlotArgs) string {
			workflow, _ := blueprintsmodule.EncodeAgentEditBlueprintSlotProposal(items)
			return workflow
		},
		Encode: func(items []blueprintsmodule.AgentEditBlueprintSlotArgs) ([]byte, error) {
			_, raw := blueprintsmodule.EncodeAgentEditBlueprintSlotProposal(items)
			return raw, nil
		},
		Persist: s.persistBlueprintProposal,
	}
}

func (s blueprintAgentStoreAdapter) persistBlueprintProposal(ctx context.Context, input blueprint.PersistProposalInput) (string, error) {
	return agentruntime.CreateProposal(ctx, agentruntime.NewSQLStore(s.app.db), agentruntime.NewCreateProposalInput(input.TenantID, input.UserID, input.SessionID, input.Workflow, input.Args, input.Preview))
}

func slotPayloadFromDraft(slot blueprint.SlotDraft) slotPayload {
	return slotPayloadFromBlueprintSource(blueprint.SlotPayloadSourceFromDraft(slot, textutil.StringPtrIfNotEmpty))
}

func slotPayloadSummary(slotID string, position int, payload slotPayload) blueprint.SlotSummary {
	return blueprint.SlotSummaryFromPayload(slotID, position, blueprintSourceFromSlotPayload(payload), orchestrator.StringPtrValue)
}

func slotPayloadFromSummary(slot blueprint.SlotSummary) slotPayload {
	return slotPayloadFromBlueprintSource(blueprint.SlotPayloadSourceFromSummary(slot, textutil.StringPtrIfNotEmpty))
}

func blueprintDraftFromSlotPayload(position int, payload slotPayload) blueprint.SlotDraft {
	return blueprint.SlotDraftFromPayload(position, blueprintSourceFromSlotPayload(payload), orchestrator.StringPtrValue)
}

func slotPayloadFromBlueprintSource(payload blueprint.SlotPayloadSource) slotPayload {
	return slotPayload{CapaianPembelajaran: payload.CapaianPembelajaran, ElemenCP: payload.ElemenCP, TujuanPembelajaran: payload.TujuanPembelajaran, MateriPokok: payload.MateriPokok, CognitiveLevel: payload.CognitiveLevel, Difficulty: payload.Difficulty, IndikatorSoal: payload.IndikatorSoal, QuestionType: payload.QuestionType, Points: payload.Points}
}

func blueprintSourceFromSlotPayload(payload slotPayload) blueprint.SlotPayloadSource {
	return blueprint.SlotPayloadSource{CapaianPembelajaran: payload.CapaianPembelajaran, ElemenCP: payload.ElemenCP, TujuanPembelajaran: payload.TujuanPembelajaran, MateriPokok: payload.MateriPokok, CognitiveLevel: payload.CognitiveLevel, Difficulty: payload.Difficulty, IndikatorSoal: payload.IndikatorSoal, QuestionType: payload.QuestionType, Points: payload.Points}
}

// From academic_years_routes.go
func (a *App) registerAcademicYearRoutes(mux *http.ServeMux) {
	academicmodule.NewHandler(academicmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) academicmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return academicmodule.AuthContext{}
			}
			return academicmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
		ValidateGradeLevel: func(ctx context.Context, tenantID, gradeLevel string) map[string]string {
			return tenancymodule.ValidateTenantGradeLevel(ctx, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, gradeLevel)
		},
	}).RegisterAcademicYearRoutes(mux)
}

// From class_sections_routes.go
func (a *App) registerClassSectionRoutes(mux *http.ServeMux) {
	academicmodule.NewHandler(academicmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) academicmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return academicmodule.AuthContext{}
			}
			return academicmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
		ValidateGradeLevel: func(ctx context.Context, tenantID, gradeLevel string) map[string]string {
			return tenancymodule.ValidateTenantGradeLevel(ctx, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, gradeLevel)
		},
	}).RegisterClassSectionRoutes(mux)
}

// From courses_routes.go
func (a *App) registerCourseRoutes(mux *http.ServeMux) {
	coursemodule.NewHandler(coursemodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) coursemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return coursemodule.AuthContext{}
			}
			return coursemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
	}).RegisterCourseRoutes(mux)
}

// From guardians_routes.go
func (a *App) registerGuardianRoutes(mux *http.ServeMux) {
	peoplemodule.NewHandler(peoplemodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) peoplemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return peoplemodule.AuthContext{}
			}
			return peoplemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
		UserIDForProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID string) (string, error) {
			return identitymodule.UserIDForProfile(ctx, e, table, profileID)
		},
		CascadeArchiveUserIfOrphan: func(ctx context.Context, e peoplemodule.DBExecer, userID string) (bool, error) {
			return identitymodule.CascadeArchiveUserIfOrphan(ctx, e, userID)
		},
		RestoreProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID, targetStatus string) error {
			return identitymodule.RestoreProfile(ctx, e, table, profileID, targetStatus)
		},
		RestoreUser: func(ctx context.Context, e peoplemodule.DBExecer, userID, overrideEmail string) (string, bool, error) {
			return identitymodule.RestoreUser(ctx, e, userID, overrideEmail)
		},
		HashPassword: hashPassword,
	}).RegisterGuardianRoutes(mux)
}

// From people_composite_routes.go
func (a *App) registerPeopleCompositeRoutes(mux *http.ServeMux) {
	h := peoplemodule.NewHandler(peoplemodule.Deps{
		DB: a.db, Logger: a.logger,
		RequirePermission: a.RequirePermission, RequireEffectiveTenant: a.RequireEffectiveTenant, RequireCSRF: a.RequireCSRF,
		AuthFromContext: func(r *http.Request) peoplemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return peoplemodule.AuthContext{}
			}
			return peoplemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
		UserIDForProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID string) (string, error) {
			return identitymodule.UserIDForProfile(ctx, e, table, profileID)
		},
		CascadeArchiveUserIfOrphan: func(ctx context.Context, e peoplemodule.DBExecer, userID string) (bool, error) {
			return identitymodule.CascadeArchiveUserIfOrphan(ctx, e, userID)
		},
		RestoreProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID, targetStatus string) error {
			return identitymodule.RestoreProfile(ctx, e, table, profileID, targetStatus)
		},
		RestoreUser: func(ctx context.Context, e peoplemodule.DBExecer, userID, overrideEmail string) (string, bool, error) {
			return identitymodule.RestoreUser(ctx, e, userID, overrideEmail)
		},
		HashPassword: hashPassword,
	})
	mux.HandleFunc("POST /api/v1/teachers/create-full", h.HandleCreateTeacherFull)
	mux.HandleFunc("POST /api/v1/students/create-full", h.HandleCreateStudentFull)
	mux.HandleFunc("POST /api/v1/staff/create-full", h.HandleCreateStaffFull)
}

// From programs_routes.go
func (a *App) registerProgramRoutes(mux *http.ServeMux) {
	programmodule.NewHandler(programmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) programmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return programmodule.AuthContext{}
			}
			return programmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
	}).RegisterProgramRoutes(mux)
}

// From staff_routes.go
func (a *App) registerStaffRoutes(mux *http.ServeMux) {
	peoplemodule.NewHandler(peoplemodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) peoplemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return peoplemodule.AuthContext{}
			}
			return peoplemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
		UserIDForProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID string) (string, error) {
			return identitymodule.UserIDForProfile(ctx, e, table, profileID)
		},
		CascadeArchiveUserIfOrphan: func(ctx context.Context, e peoplemodule.DBExecer, userID string) (bool, error) {
			return identitymodule.CascadeArchiveUserIfOrphan(ctx, e, userID)
		},
		RestoreProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID, targetStatus string) error {
			return identitymodule.RestoreProfile(ctx, e, table, profileID, targetStatus)
		},
		RestoreUser: func(ctx context.Context, e peoplemodule.DBExecer, userID, overrideEmail string) (string, bool, error) {
			return identitymodule.RestoreUser(ctx, e, userID, overrideEmail)
		},
	}).RegisterStaffRoutes(mux)
}

// From students_routes.go
func (a *App) registerStudentRoutes(mux *http.ServeMux) {
	peoplemodule.NewHandler(peoplemodule.Deps{
		DB: a.db, Logger: a.logger,
		RequirePermission: a.RequirePermission, RequireEffectiveTenant: a.RequireEffectiveTenant, RequireCSRF: a.RequireCSRF,
		AuthFromContext: func(r *http.Request) peoplemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return peoplemodule.AuthContext{}
			}
			return peoplemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
		UserIDForProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID string) (string, error) {
			return identitymodule.UserIDForProfile(ctx, e, table, profileID)
		},
		CascadeArchiveUserIfOrphan: func(ctx context.Context, e peoplemodule.DBExecer, userID string) (bool, error) {
			return identitymodule.CascadeArchiveUserIfOrphan(ctx, e, userID)
		},
		RestoreProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID, targetStatus string) error {
			return identitymodule.RestoreProfile(ctx, e, table, profileID, targetStatus)
		},
		RestoreUser: func(ctx context.Context, e peoplemodule.DBExecer, userID, overrideEmail string) (string, bool, error) {
			return identitymodule.RestoreUser(ctx, e, userID, overrideEmail)
		},
		HashPassword: hashPassword,
	}).RegisterStudentRoutes(mux)
}

// From subjects_routes.go
func (a *App) registerSubjectRoutes(mux *http.ServeMux) {
	subjectsmodule.NewHandler(subjectsmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) subjectsmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return subjectsmodule.AuthContext{}
			}
			return subjectsmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
	}).RegisterRoutes(mux)
}

// From teachers_routes.go
func (a *App) registerTeacherRoutes(mux *http.ServeMux) {
	peoplemodule.NewHandler(peoplemodule.Deps{
		DB: a.db, Logger: a.logger,
		RequirePermission: a.RequirePermission, RequireEffectiveTenant: a.RequireEffectiveTenant, RequireCSRF: a.RequireCSRF,
		AuthFromContext: func(r *http.Request) peoplemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return peoplemodule.AuthContext{}
			}
			return peoplemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
		UserIDForProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID string) (string, error) {
			return identitymodule.UserIDForProfile(ctx, e, table, profileID)
		},
		CascadeArchiveUserIfOrphan: func(ctx context.Context, e peoplemodule.DBExecer, userID string) (bool, error) {
			return identitymodule.CascadeArchiveUserIfOrphan(ctx, e, userID)
		},
		RestoreProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID, targetStatus string) error {
			return identitymodule.RestoreProfile(ctx, e, table, profileID, targetStatus)
		},
		RestoreUser: func(ctx context.Context, e peoplemodule.DBExecer, userID, overrideEmail string) (string, bool, error) {
			return identitymodule.RestoreUser(ctx, e, userID, overrideEmail)
		},
		HashPassword: hashPassword,
	}).RegisterTeacherRoutes(mux)
}

// From teacher_subjects_routes.go
func (a *App) registerTeacherSubjectRoutes(mux *http.ServeMux) {
	academicmodule.NewHandler(academicmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) academicmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return academicmodule.AuthContext{}
			}
			return academicmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
		ValidateGradeLevel: func(ctx context.Context, tenantID, gradeLevel string) map[string]string {
			return tenancymodule.ValidateTenantGradeLevel(ctx, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, gradeLevel)
		},
	}).RegisterTeacherSubjectRoutes(mux)
}

// From tenants_routes.go
func (a *App) registerTenantRoutes(mux *http.ServeMux) {
	tenancymodule.NewHandler(tenancymodule.Deps{
		DB: a.db, Logger: a.logger,
		RequirePermission: a.RequirePermission, RequireCSRF: a.RequireCSRF,
		AuthFromContext: func(r *http.Request) tenancymodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return tenancymodule.AuthContext{}
			}
			return tenancymodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
		UploadTenantLogo: func(ctx context.Context, key, contentType string, body io.Reader) (string, error) {
			return a.uploadTenantLogo(ctx, key, contentType, body)
		},
		TenantLogoObjectKey:    storage.TenantLogoObjectKey,
		AllowedLogoContentType: storage.AllowedLogoContentType,
	}).RegisterTenantRoutes(mux)
}

func (a *App) uploadTenantLogo(ctx context.Context, key, contentType string, body io.Reader) (string, error) {
	return storage.UploadTenantLogoToR2(ctx, storage.R2Config{
		Endpoint:  a.cfg.R2Endpoint,
		AccessKey: a.cfg.R2AccessKey,
		SecretKey: a.cfg.R2SecretKey,
		Bucket:    a.cfg.R2Bucket,
		PublicURL: a.cfg.R2PublicURL,
	}, key, contentType, body)
}

func (a *App) registerCurriculumCPRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/curriculum/cp-references", a.handleListCPReferences)
	mux.HandleFunc("GET /api/v1/curriculum/cp-references/{id}", a.handleGetCPReference)
	mux.HandleFunc("POST /api/v1/curriculum/cp-references", a.handleCreateCPReference)
	mux.HandleFunc("PATCH /api/v1/curriculum/cp-references/{id}", a.handleUpdateCPReference)
	mux.HandleFunc("POST /api/v1/curriculum/cp-references/{id}/elements", a.handleCreateCPElement)
	mux.HandleFunc("PATCH /api/v1/curriculum/cp-elements/{id}", a.handleUpdateCPElement)
	mux.HandleFunc("DELETE /api/v1/curriculum/cp-elements/{id}", a.handleDeleteCPElement)
	mux.HandleFunc("POST /api/v1/curriculum/cp-references/seed", a.handleSeedCPReference)
}

func (a *App) handleListCPReferences(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "academic:read") {
		return
	}
	p := httpx.ParsePagination(r)
	items, total, err := curriculummodule.ListCPReferences(r.Context(), a.db, curriculummodule.ListCPReferencesFilter{
		Search: strings.TrimSpace(httpx.QueryString(r, "search", "")),
		Level:  strings.TrimSpace(httpx.QueryString(r, "level", "")),
		Phases: strings.Split(httpx.QueryString(r, "phase", ""), ","),
		Limit:  p.PageSize,
		Offset: p.Offset,
	})
	if err != nil {
		a.logger.Error("list cp references failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "cp_lookup_failed", "Could not load CP references", r)
		return
	}
	writeJSON(w, http.StatusOK, httpx.NewPaginatedResponse(items, p, total))
}

func (a *App) handleGetCPReference(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "academic:read") {
		return
	}
	ref, ok := a.loadCPReference(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, ref)
}

func (a *App) requirePlatformCPWrite(w http.ResponseWriter, r *http.Request) bool {
	if !a.RequireCSRF(w, r) {
		return false
	}
	auth := AuthFromContext(r.Context())
	if auth == nil {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthenticated", "Not authenticated", r)
		return false
	}
	if auth.IsPlatformAdmin || hasAnyRole(auth, "master_admin", "platform_admin") {
		return true
	}
	writeErrorJSON(w, http.StatusForbidden, "forbidden", "Only platform admins can modify official CP master data", r)
	return false
}

func hasAnyRole(auth *AuthContext, roles ...string) bool {
	if auth == nil {
		return false
	}
	for _, have := range auth.Roles {
		for _, want := range roles {
			if have == want {
				return true
			}
		}
	}
	return false
}

func (a *App) handleCreateCPReference(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	var req struct {
		LevelCode, LevelName, SubjectCode, SubjectName, Phase, GeneralCP, SourceURL string
		Elements                                                                    []struct {
			Name, Content string `json:",omitempty"`
		}
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	elements := make([]curriculummodule.SaveCPReferenceElement, 0, len(req.Elements))
	for i, el := range req.Elements {
		elements = append(elements, curriculummodule.SaveCPReferenceElement{Name: el.Name, Content: el.Content, SortOrder: i + 1})
	}
	refID, fields, err := curriculummodule.SaveValidatedCPReferenceWithElements(r.Context(), a.db, curriculummodule.SaveCPReferenceCommand{
		Reference: curriculummodule.UpsertCPReferenceCommand{LevelCode: req.LevelCode, LevelName: req.LevelName, SubjectCode: req.SubjectCode, SubjectName: req.SubjectName, Phase: req.Phase, GeneralCP: req.GeneralCP, SourceName: curriculummodule.CPSourceName, SourceURL: req.SourceURL},
		Elements:  elements,
	})
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}
	if err != nil {
		a.logger.Error("create cp reference failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create CP reference", r)
		return
	}
	a.audit(r.Context(), nil, AuthFromContext(r.Context()).UserID, "curriculum_cp.create", "curriculum_cp_reference", refID, r)
	ref, _ := a.loadCPReference(w, r, refID)
	writeJSON(w, http.StatusCreated, ref)
}

func (a *App) handleUpdateCPReference(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	id := r.PathValue("id")
	var req struct {
		SubjectName, GeneralCP, Status *string `json:",omitempty"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if req.Status != nil && *req.Status != "active" && *req.Status != "archived" {
		writeValidationError(w, map[string]string{"status": "Must be active or archived"}, r)
		return
	}
	n, err := curriculummodule.UpdateCPReference(r.Context(), a.db, id, req.SubjectName, req.GeneralCP, req.Status)
	if err != nil {
		a.logger.Error("update cp reference failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update CP reference", r)
		return
	}
	if n == 0 {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "CP reference not found", r)
		return
	}
	a.audit(r.Context(), nil, AuthFromContext(r.Context()).UserID, "curriculum_cp.update", "curriculum_cp_reference", id, r)
	ref, _ := a.loadCPReference(w, r, id)
	writeJSON(w, http.StatusOK, ref)
}

func (a *App) handleCreateCPElement(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	var req struct {
		Name, Content string
		SortOrder     int
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	id, fields, err := curriculummodule.SaveCPElement(r.Context(), a.db, curriculummodule.SaveCPElementCommand{ReferenceID: r.PathValue("id"), Name: req.Name, Content: req.Content, SortOrder: req.SortOrder})
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}
	if err != nil {
		a.logger.Error("create cp element failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create CP element", r)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (a *App) handleUpdateCPElement(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	var req struct {
		Name, Content *string
		SortOrder     *int
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	n, err := curriculummodule.UpdateCPElement(r.Context(), a.db, r.PathValue("id"), req.Name, req.Content, req.SortOrder)
	if err != nil {
		a.logger.Error("update cp element failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update CP element", r)
		return
	}
	if n == 0 {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "CP element not found", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": r.PathValue("id"), "status": "updated"})
}

func (a *App) handleDeleteCPElement(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	n, err := curriculummodule.DeleteCPElement(r.Context(), a.db, r.PathValue("id"))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed", "Could not delete CP element", r)
		return
	}
	if n == 0 {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "CP element not found", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

func (a *App) handleSeedCPReference(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	var req struct{ LevelCode, SubjectCode, Phase string }
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	ref, fields, err := curriculummodule.SeedKemendikCPReference(r.Context(), a.db, http.DefaultClient, req.LevelCode, req.SubjectCode, req.Phase)
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}
	if err != nil {
		a.logger.Error("seed cp reference failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "seed_failed", "Could not seed CP reference from Kemendikdasmen", r)
		return
	}
	a.audit(r.Context(), nil, AuthFromContext(r.Context()).UserID, "curriculum_cp.seed", "curriculum_cp_reference", ref.ID, r)
	writeJSON(w, http.StatusOK, ref)
}

func (a *App) loadCPReference(w http.ResponseWriter, r *http.Request, id string) (curriculummodule.CPReferenceRow, bool) {
	row, err := curriculummodule.LoadCPReference(r.Context(), a.db, id)
	if err == sql.ErrNoRows {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "CP reference not found", r)
		return row, false
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "cp_lookup_failed", "Could not load CP reference", r)
		return row, false
	}
	return row, true
}

// Exams: list, create, edit, archive, restore, publish.
//
// RBAC:
//
//	exams:read   for list/get
//	exams:write  for create/update/archive/publish
//
// Teachers may only author exams whose subject is in their teacher_subjects.
// Admins are unrestricted within their tenant. Enforcement lives in the exams module.
func (a *App) registerExamRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/exams", a.handleListExams)
	mux.HandleFunc("POST /api/v1/exams", a.handleCreateExam)
	mux.HandleFunc("GET /api/v1/exams/{id}", a.handleGetExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}", a.handleUpdateExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/publish", a.handlePublishExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/archive", a.handleArchiveExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/restore", a.handleRestoreExam)
	mux.HandleFunc("DELETE /api/v1/exams/{id}", a.handleHardDeleteExam)
}

func (a *App) handleCreateExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateExam(w, r)
}

func (a *App) handleListExams(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListExams(w, r)
}

func (a *App) handleGetExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetExam(w, r)
}

func (a *App) handleUpdateExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateExam(w, r)
}

func (a *App) handlePublishExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandlePublishExam(w, r)
}

func (a *App) handleArchiveExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleArchiveExam(w, r)
}

func (a *App) handleHardDeleteExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleHardDeleteExam(w, r)
}

func (a *App) handleRestoreExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleRestoreExam(w, r)
}

func (a *App) registerExamQuestionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/exams/{id}/questions", a.handleListQuestions)
	mux.HandleFunc("POST /api/v1/exams/{id}/questions", a.handleCreateQuestion)
	mux.HandleFunc("POST /api/v1/exams/{id}/questions/from-slot", a.handleCreateQuestionFromSlot)
	mux.HandleFunc("GET /api/v1/questions/{questionId}", a.handleGetQuestion)
	mux.HandleFunc("PATCH /api/v1/questions/{questionId}", a.handleUpdateQuestion)
	mux.HandleFunc("DELETE /api/v1/questions/{questionId}", a.handleDeleteQuestion)
	mux.HandleFunc("POST /api/v1/questions/{questionId}/options", a.handleCreateOption)
	mux.HandleFunc("PATCH /api/v1/options/{optionId}", a.handleUpdateOption)
	mux.HandleFunc("DELETE /api/v1/options/{optionId}", a.handleDeleteOption)
}

// --- List ---

// From questions_read_handlers.go
func (a *App) handleListQuestions(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListQuestions(w, r)
}

func (a *App) handleGetQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetQuestion(w, r)
}

// From questions_delete_handler.go
func (a *App) handleDeleteQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteQuestion(w, r)
}

// --- Options CRUD ---

// From question_options_handlers.go
func (a *App) handleCreateOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateOption(w, r)
}

func (a *App) handleUpdateOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateOption(w, r)
}

func (a *App) handleDeleteOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteOption(w, r)
}

// From questions_create_from_slot_handler.go
func (a *App) handleCreateQuestionFromSlot(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateQuestionFromSlot(w, r)
}

// From question_moves.go
func (a *App) registerQuestionMoveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/exams/{id}/questions/move", a.handleMoveQuestion)
	mux.HandleFunc("GET /api/v1/exams/{id}/groups", a.handleListExamGroups)
	mux.HandleFunc("POST /api/v1/exams/{id}/groups", a.handleCreateQuestionGroup)
	mux.HandleFunc("PATCH /api/v1/groups/{groupId}", a.handleUpdateQuestionGroup)
	mux.HandleFunc("DELETE /api/v1/groups/{groupId}", a.handleDeleteQuestionGroup)
}

func (a *App) handleListExamGroups(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListExamGroups(w, r)
}

func (a *App) handleMoveQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleMoveQuestion(w, r)
}

func (a *App) handleCreateQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateQuestionGroup(w, r)
}

func (a *App) handleUpdateQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateQuestionGroup(w, r)
}

func (a *App) handleDeleteQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteQuestionGroup(w, r)
}

func (a *App) examModuleDeps() examsmodule.Deps {
	return examsmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		RequireExamAccess: func(w http.ResponseWriter, r *http.Request, examID string, action examsmodule.ExamAction) bool {
			return a.requireExamAccess(w, r, examID, action)
		},
		ValidateGradeLevel: func(r *http.Request, tenantID string, gradeLevel string) map[string]string {
			return tenancymodule.ValidateTenantGradeLevel(r.Context(), func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, gradeLevel)
		},
		ValidateGroupForExam: func(ctx context.Context, tenantID, examID, groupID string) map[string]string {
			return examsmodule.ValidateGroupForExam(ctx, a.db, tenantID, examID, groupID)
		},
		ValidateStimulusForExam: func(ctx context.Context, tenantID, examID, stimulusID string) map[string]string {
			return examsmodule.ValidateStimulusForExam(ctx, a.db, tenantID, examID, stimulusID)
		},
		ValidateSlotForExam: func(ctx context.Context, tenantID, examID, slotID string, forceLink bool, excludeQuestionID string) map[string]string {
			return examsmodule.ValidateSlotForExam(ctx, a.db, tenantID, examID, slotID, forceLink, excludeQuestionID)
		},
		HashContent:              questionsdomain.HashContent,
		NormalizeQuestionContent: questionsdomain.NormalizeQuestionContent,
		NextSectionPosition:      examsmodule.NextSectionPosition,
		IsAdminOverrideRole: func(auth examsmodule.AuthContext) bool {
			return collabdomain.IsAdminOverrideRole(false, auth.Roles)
		},
		AuthFromContext: func(r *http.Request) examsmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return examsmodule.AuthContext{}
			}
			return examsmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}
		},
		ReadJSON: readJSON,
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
	}
}

// From exam_sections_routes.go
func (a *App) registerExamSectionRoutes(mux *http.ServeMux) {
	examsmodule.NewHandler(examsmodule.Deps{
		DB: a.db, Logger: a.logger,
		RequirePermission: a.RequirePermission, RequireEffectiveTenant: a.RequireEffectiveTenant, RequireCSRF: a.RequireCSRF,
		RequireExamAccess: func(w http.ResponseWriter, r *http.Request, examID string, action examsmodule.ExamAction) bool {
			return a.requireExamAccess(w, r, examID, action)
		},
		AuthFromContext: func(r *http.Request) examsmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return examsmodule.AuthContext{}
			}
			return examsmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
	}).RegisterExamSectionRoutes(mux)
}

// From stimuli_routes.go
func (a *App) registerStimuliRoutes(mux *http.ServeMux) {
	examsmodule.NewHandler(a.examModuleDeps()).RegisterStimuliRoutes(mux)
}

// From exam_curriculum_context.go
func (a *App) registerExamCurriculumContextRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/exams/{id}/curriculum-context", a.handleGetExamCurriculumContext)
}

func (a *App) handleGetExamCurriculumContext(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	resp, err := a.ensureExamCurriculumContext(r.Context(), tenantID, examID)
	if err != nil {
		a.logger.Error("ensure exam curriculum context failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, examsmodule.CurriculumContextErrorCode(), examsmodule.CurriculumContextErrorMessage(), r)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) ensureExamCurriculumContext(ctx context.Context, tenantID, examID string) (examsmodule.CurriculumContextResponse, error) {
	return examsmodule.EnsureCurriculumContextWithClient(ctx, a.db, a.db, http.DefaultClient, tenantID, examID)
}

func (a *App) registerUserRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/users", a.handleListUsers)
	mux.HandleFunc("POST /api/v1/users", a.handleCreateUser)
	mux.HandleFunc("PATCH /api/v1/users/{id}", a.handleUpdateUser)
	mux.HandleFunc("PATCH /api/v1/users/{id}/archive", a.handleArchiveUser)
	mux.HandleFunc("PATCH /api/v1/users/{id}/restore", a.handleRestoreUser)
}

// --- List Users ---

func (a *App) handleListUsers(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:read") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")
	roleFilter := httpx.QueryString(r, "role", "")

	users, total, err := identitymodule.ListUsers(r.Context(), a.db, tenantID, identitymodule.UserListFilter{Search: search, Status: status, Role: roleFilter, Limit: p.PageSize, Offset: p.Offset})
	if err != nil {
		a.logger.Error("list users failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "users_lookup_failed", "Could not load users", r)
		return
	}

	writeJSON(w, http.StatusOK, httpx.NewPaginatedResponse(users, p, total))
}

// --- Create User ---

func (a *App) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var req struct {
		Email       string `json:"email"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
		RoleSlug    string `json:"roleSlug"`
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
	if req.DisplayName == "" {
		fields["displayName"] = "Display name is required"
	}
	if req.Password == "" {
		fields["password"] = "Password is required"
	}
	if len(req.Password) > 0 && len(req.Password) < 6 {
		fields["password"] = "Password must be at least 6 characters"
	}
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}

	if req.RoleSlug == "" {
		req.RoleSlug = "school_admin"
	}

	// Check email uniqueness
	exists, _ := identitymodule.UserExistsByEmail(r.Context(), a.db, req.Email)
	if exists {
		writeValidationError(w, map[string]string{"email": "Email already in use"}, r)
		return
	}

	// Create user
	auth := AuthFromContext(r.Context())
	hash := hashPassword(req.Password)

	userID, err := identitymodule.CreateUser(r.Context(), a.db, identitymodule.CreateUserInput{TenantID: tenantID, Email: req.Email, DisplayName: req.DisplayName, PasswordHash: hash, RoleSlug: req.RoleSlug})
	if err != nil {
		a.logger.Error("commit failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create user", r)
		return
	}

	// Audit
	a.audit(r.Context(), &tenantID, auth.UserID, "users.create", "user", userID, r)

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":          userID,
		"email":       req.Email,
		"displayName": req.DisplayName,
		"status":      "active",
	})
}

// --- Update User ---

func (a *App) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	userID := r.PathValue("id")
	if userID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "User ID is required", r)
		return
	}

	// Verify user belongs to tenant
	exists, _ := identitymodule.UserBelongsToTenant(r.Context(), a.db, tenantID, userID)
	if !exists {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "User not found", r)
		return
	}

	var req struct {
		DisplayName *string `json:"displayName"`
		Email       *string `json:"email"`
		Password    *string `json:"password"`
		Status      *string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	// Build update
	if req.Email != nil {
		email := strings.TrimSpace(*req.Email)
		if email == "" {
			writeValidationError(w, map[string]string{"email": "Email is required"}, r)
			return
		}
		// Check uniqueness
		emailTaken, _ := identitymodule.UserEmailTakenByOther(r.Context(), a.db, email, userID)
		if emailTaken {
			writeValidationError(w, map[string]string{"email": "Email already in use"}, r)
			return
		}
		req.Email = &email
	}
	var passwordHash *string
	if req.Password != nil {
		password := *req.Password
		if len(password) < 6 {
			writeValidationError(w, map[string]string{"password": "Password must be at least 6 characters"}, r)
			return
		}
		hash := hashPassword(password)
		passwordHash = &hash
	}
	if err := identitymodule.UpdateUser(r.Context(), a.db, identitymodule.UpdateUserInput{UserID: userID, Email: req.Email, DisplayName: req.DisplayName, PasswordHash: passwordHash, Status: req.Status}); err != nil {
		a.logger.Error("update user failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update user", r)
		return
	}

	// Audit
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID, "users.update", "user", userID, r)

	// Return updated user
	updated, _ := identitymodule.LoadUser(r.Context(), a.db, userID)

	writeJSON(w, http.StatusOK, map[string]any{
		"id":          userID,
		"email":       updated.Email,
		"displayName": updated.DisplayName,
		"status":      updated.Status,
	})
}

// --- Archive User ---

func (a *App) handleArchiveUser(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	userID := r.PathValue("id")
	if userID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "User ID is required", r)
		return
	}

	// Verify user belongs to tenant
	exists, _ := identitymodule.UserBelongsToTenant(r.Context(), a.db, tenantID, userID)
	if !exists {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "User not found", r)
		return
	}

	if err := identitymodule.ArchiveUserWithProfiles(r.Context(), a.db, userID); err != nil {
		a.logger.Error("archive user failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "archive_failed", "Could not archive user", r)
		return
	}

	// Audit
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID, "users.archive", "user", userID, r)

	writeJSON(w, http.StatusOK, map[string]any{"status": "archived"})
}

// --- Restore User ---

func (a *App) handleRestoreUser(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	userID := r.PathValue("id")
	if userID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "User ID is required", r)
		return
	}

	// Verify user belongs to tenant
	exists, _ := identitymodule.UserBelongsToTenant(r.Context(), a.db, tenantID, userID)
	if !exists {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "User not found", r)
		return
	}

	// Optional admin override when the original email is already taken by
	// somebody else (e.g. school re-issued it after archive).
	var req struct {
		Email *string `json:"email"`
	}
	_ = readJSON(r, &req)
	override := ""
	if req.Email != nil {
		override = strings.TrimSpace(*req.Email)
	}

	resolved, taken, err := identitymodule.RestoreUser(r.Context(), a.db, userID, override)
	if err != nil {
		a.logger.Error("restore user failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "restore_failed", "Could not restore user", r)
		return
	}
	if taken {
		writeValidationError(w, map[string]string{
			"email": "Email " + resolved + " is already in use. Provide a different email to restore this user.",
		}, r)
		return
	}

	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID, "users.restore", "user", userID, r)

	writeJSON(w, http.StatusOK, map[string]any{
		"id":     userID,
		"status": "active",
		"email":  resolved,
	})
}

// --- Helpers ---

func (a *App) registerRoleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/roles", a.handleListRoles)
}

func (a *App) handleListRoles(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:read") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	roles, err := identitymodule.ListRoles(r.Context(), a.db, tenantID)
	if err != nil {
		a.logger.Error("list roles failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "roles_lookup_failed", "Could not load roles", r)
		return
	}

	if roles == nil {
		roles = []identitymodule.RoleRow{}
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": roles})
}

func (a *App) registerCollaboratorRoutes(mux *http.ServeMux) {
	// Exams
	mux.HandleFunc("GET /api/v1/exams/{id}/collaborators",
		a.handleListExamCollaborators)
	mux.HandleFunc("POST /api/v1/exams/{id}/collaborators",
		a.handleInviteExamCollaborator)
	mux.HandleFunc("PATCH /api/v1/exam-collaborators/{collabId}",
		a.handleUpdateExamCollaborator)
	mux.HandleFunc("DELETE /api/v1/exam-collaborators/{collabId}",
		a.handleRemoveExamCollaborator)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/transfer-ownership",
		a.handleTransferExamOwnership)

	// Courses
	mux.HandleFunc("GET /api/v1/courses/{id}/collaborators",
		a.handleListCourseCollaborators)
	mux.HandleFunc("POST /api/v1/courses/{id}/collaborators",
		a.handleInviteCourseCollaborator)
	mux.HandleFunc("PATCH /api/v1/course-collaborators/{collabId}",
		a.handleUpdateCourseCollaborator)
	mux.HandleFunc("DELETE /api/v1/course-collaborators/{collabId}",
		a.handleRemoveCourseCollaborator)
	mux.HandleFunc("PATCH /api/v1/courses/{id}/transfer-ownership",
		a.handleTransferCourseOwnership)

	// Blueprint templates
	mux.HandleFunc("GET /api/v1/blueprint-templates/{id}/collaborators",
		a.handleListBlueprintCollaborators)
	mux.HandleFunc("POST /api/v1/blueprint-templates/{id}/collaborators",
		a.handleInviteBlueprintCollaborator)
	mux.HandleFunc("PATCH /api/v1/blueprint-template-collaborators/{collabId}",
		a.handleUpdateBlueprintCollaborator)
	mux.HandleFunc("DELETE /api/v1/blueprint-template-collaborators/{collabId}",
		a.handleRemoveBlueprintCollaborator)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/transfer-ownership",
		a.handleTransferBlueprintOwnership)
}

// resourceSpec captures the bits that differ between exam / course /
// blueprint collaboration. Everything else is shared.
type resourceSpec struct {
	label                 string // user-facing noun
	parentTable           string // exams, courses, blueprint_templates
	collabTable           string // exam_collaborators, ...
	parentFKColumn        string // exam_id, course_id, template_id
	auditPrefix           string // "exams", "courses", "blueprint_templates"
	requireAccess         func(w http.ResponseWriter, r *http.Request, parentID string, action collabdomain.AccessAction) bool
	moduleSpec            collabmodule.ResourceSpec
	resolveAccessByCollab func(ctx context.Context, collabID string) (parentID string, tenantID string, err error)
}

func (a *App) examSpec() resourceSpec {
	return resourceSpec{
		label:          "exam",
		parentTable:    "exams",
		collabTable:    "exam_collaborators",
		parentFKColumn: "exam_id",
		auditPrefix:    "exams",
		requireAccess:  a.requireExamAccess,
		moduleSpec:     collabmodule.ResourceSpec{ParentTable: "exams", CollabTable: "exam_collaborators", ParentFKColumn: "exam_id"},
		resolveAccessByCollab: func(ctx context.Context, collabID string) (string, string, error) {
			return collabmodule.ResolveCollaboratorParent(ctx, a.db, collabmodule.ResourceSpec{ParentTable: "exams", CollabTable: "exam_collaborators", ParentFKColumn: "exam_id"}, collabID)
		},
	}
}

func (a *App) courseSpec() resourceSpec {
	return resourceSpec{
		label:          "course",
		parentTable:    "courses",
		collabTable:    "course_collaborators",
		parentFKColumn: "course_id",
		auditPrefix:    "courses",
		requireAccess:  a.requireCourseAccess,
		moduleSpec:     collabmodule.ResourceSpec{ParentTable: "courses", CollabTable: "course_collaborators", ParentFKColumn: "course_id"},
		resolveAccessByCollab: func(ctx context.Context, collabID string) (string, string, error) {
			return collabmodule.ResolveCollaboratorParent(ctx, a.db, collabmodule.ResourceSpec{ParentTable: "courses", CollabTable: "course_collaborators", ParentFKColumn: "course_id"}, collabID)
		},
	}
}

func (a *App) blueprintSpec() resourceSpec {
	return resourceSpec{
		label:          "blueprint template",
		parentTable:    "blueprint_templates",
		collabTable:    "blueprint_template_collaborators",
		parentFKColumn: "template_id",
		auditPrefix:    "blueprint_templates",
		requireAccess:  a.requireBlueprintAccess,
		moduleSpec:     collabmodule.ResourceSpec{ParentTable: "blueprint_templates", CollabTable: "blueprint_template_collaborators", ParentFKColumn: "template_id"},
		resolveAccessByCollab: func(ctx context.Context, collabID string) (string, string, error) {
			return collabmodule.ResolveCollaboratorParent(ctx, a.db, collabmodule.ResourceSpec{ParentTable: "blueprint_templates", CollabTable: "blueprint_template_collaborators", ParentFKColumn: "template_id"}, collabID)
		},
	}
}

// --- Generic implementations ---

func (a *App) listCollaborators(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	parentID := r.PathValue("id")
	if parentID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Resource ID is required", r)
		return
	}
	if !spec.requireAccess(w, r, parentID, ActionRead) {
		return
	}

	list, err := collabmodule.ListCollaborators(r.Context(), a.db, spec.moduleSpec, parentID)
	if err != nil {
		a.logger.Error("list collaborators failed", "error", err, "label", spec.label)
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load collaborators", r)
		return
	}
	collabs := list.Collaborators

	// Frontend ShareDialog reads { owner, collaborators } directly. We
	// also keep `data` (legacy) so older callers keep working until
	// they migrate.
	var ownerJSON any
	if list.Owner != nil {
		ownerJSON = map[string]any{
			"id":          list.Owner.ID,
			"userId":      list.Owner.UserID,
			"displayName": list.Owner.DisplayName,
			"email":       list.Owner.Email,
			"role":        "owner",
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"owner":         ownerJSON,
		"collaborators": collabs,
		"data":          collabs,
	})
}

func (a *App) inviteCollaborator(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	parentID := r.PathValue("id")
	if parentID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Resource ID is required", r)
		return
	}
	if !spec.requireAccess(w, r, parentID, ActionManage) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	var req struct {
		UserID string `json:"userId"`
		Role   string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.UserID = strings.TrimSpace(req.UserID)
	req.Role = strings.TrimSpace(req.Role)
	fields := map[string]string{}
	if req.UserID == "" {
		fields["userId"] = "userId is required"
	}
	if req.Role != "editor" && req.Role != "viewer" {
		fields["role"] = "role must be 'editor' or 'viewer'"
	}
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}

	// Verify the invitee belongs to the same tenant
	inTenant, _ := collabmodule.IsUserActiveTenantMember(r.Context(), a.db, tenantID, req.UserID)
	if !inTenant {
		writeValidationError(w, map[string]string{
			"userId": "User is not a member of this tenant",
		}, r)
		return
	}

	// Cannot invite the owner — they already have full access
	ownerID, _ := collabmodule.LoadOwnerID(r.Context(), a.db, spec.moduleSpec, parentID)
	if ownerID == req.UserID {
		writeValidationError(w, map[string]string{
			"userId": "User is already the owner of this resource",
		}, r)
		return
	}

	auth := AuthFromContext(r.Context())
	id, err := collabmodule.InviteCollaborator(r.Context(), a.db, spec.moduleSpec, collabmodule.InviteCollaboratorInput{TenantID: tenantID, ParentID: parentID, UserID: req.UserID, Role: req.Role, InvitedBy: auth.UserID})
	if err != nil {
		a.logger.Error("invite collaborator failed", "error", err, "label", spec.label)
		writeErrorJSON(w, http.StatusInternalServerError, "invite_failed",
			"Could not invite collaborator", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID,
		spec.auditPrefix+".collaborator_invited", spec.label, parentID, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "role": req.Role})
}

func (a *App) updateCollaborator(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	collabID := r.PathValue("collabId")
	if collabID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Collaborator ID is required", r)
		return
	}
	parentID, _, err := spec.resolveAccessByCollab(r.Context(), collabID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Collaborator not found", r)
		return
	}
	// Updating a role is a manage action
	if !spec.requireAccess(w, r, parentID, ActionManage) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var req struct {
		Role string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if req.Role != "editor" && req.Role != "viewer" {
		writeValidationError(w, map[string]string{"role": "role must be 'editor' or 'viewer'"}, r)
		return
	}
	if err := collabmodule.UpdateCollaboratorRole(r.Context(), a.db, spec.moduleSpec, collabID, req.Role); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update collaborator", r)
		return
	}

	auth := AuthFromContext(r.Context())
	tenantID := a.RequireEffectiveTenant(w, r)
	a.audit(r.Context(), &tenantID, auth.UserID,
		spec.auditPrefix+".collaborator_role_changed", spec.label, parentID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": collabID, "role": req.Role})
}

// removeCollaborator handles two distinct cases:
//
//  1. Manage actor removes someone (anyone but the owner)
//  2. The collaborator removes themselves ("leave"). This is allowed
//     even without manage permission — leaving is always self-permitted.
//
// Owner cannot be removed via this path; they must transfer ownership
// first. There's no row in the collaborators table for the owner, so
// this case never arises naturally.
func (a *App) removeCollaborator(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	collabID := r.PathValue("collabId")
	if collabID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Collaborator ID is required", r)
		return
	}
	parentID, tenantID, err := spec.resolveAccessByCollab(r.Context(), collabID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Collaborator not found", r)
		return
	}

	auth := AuthFromContext(r.Context())
	// Determine if this is a self-leave or an admin removal
	collabUserID, _ := collabmodule.LoadCollaboratorUserID(r.Context(), a.db, spec.moduleSpec, collabID)

	isSelfLeave := collabUserID == auth.UserID
	if !isSelfLeave {
		if !spec.requireAccess(w, r, parentID, ActionManage) {
			return
		}
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	removed, err := collabmodule.RemoveCollaborator(r.Context(), a.db, spec.moduleSpec, collabID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "remove_failed",
			"Could not remove collaborator", r)
		return
	}
	if !removed {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Collaborator not found", r)
		return
	}

	auditAction := spec.auditPrefix + ".collaborator_removed"
	if isSelfLeave {
		auditAction = spec.auditPrefix + ".collaborator_left"
	}
	a.audit(r.Context(), &tenantID, auth.UserID, auditAction, spec.label, parentID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": collabID, "status": "removed"})
}

// transferOwnership atomically reassigns ownership to a new user. The
// old owner is automatically demoted to `editor` so they don't lose
// access entirely (per ADR-0009 anti-self-lockout). Tenant admin can
// also force-transfer (e.g. teacher resignation).
//
// In one transaction:
//  1. Verify caller is current owner OR tenant admin
//  2. Verify newOwner is in the same tenant
//  3. UPDATE parent_table SET owner_user_id = newOwner
//  4. DELETE FROM collab_table WHERE user_id = newOwner  (was collaborator → no longer needed)
//  5. INSERT INTO collab_table for old owner as editor (skip if old owner == new owner)
//  6. Audit
func (a *App) transferOwnership(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	parentID := r.PathValue("id")
	if parentID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Resource ID is required", r)
		return
	}
	// We use ActionManage since only the owner (or admin) can transfer.
	// The require* helper already enforces this.
	if !spec.requireAccess(w, r, parentID, ActionManage) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	var req struct {
		NewOwnerID string `json:"newOwnerId"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.NewOwnerID = strings.TrimSpace(req.NewOwnerID)
	if req.NewOwnerID == "" {
		writeValidationError(w, map[string]string{"newOwnerId": "newOwnerId is required"}, r)
		return
	}

	// New owner must be in the same tenant
	inTenant, _ := collabmodule.IsUserActiveTenantMember(r.Context(), a.db, tenantID, req.NewOwnerID)
	if !inTenant {
		writeValidationError(w, map[string]string{
			"newOwnerId": "New owner is not a member of this tenant",
		}, r)
		return
	}

	auth := AuthFromContext(r.Context())
	oldOwnerID, changed, err := collabmodule.TransferOwnership(r.Context(), a.db, spec.moduleSpec, collabmodule.TransferOwnershipInput{TenantID: tenantID, ParentID: parentID, NewOwnerID: req.NewOwnerID, ActorUserID: auth.UserID})
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "transfer_failed",
			"Could not finalize transfer", r)
		return
	}
	if !changed {
		writeJSON(w, http.StatusOK, map[string]any{
			"id": parentID, "ownerId": oldOwnerID, "status": "no_change",
		})
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID,
		spec.auditPrefix+".ownership_transferred", spec.label, parentID, r)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":      parentID,
		"ownerId": req.NewOwnerID,
		"status":  "transferred",
	})
}

// --- Adapter handlers per resource type (thin wrappers) ---

func (a *App) handleListExamCollaborators(w http.ResponseWriter, r *http.Request) {
	a.listCollaborators(w, r, a.examSpec())
}
func (a *App) handleInviteExamCollaborator(w http.ResponseWriter, r *http.Request) {
	a.inviteCollaborator(w, r, a.examSpec())
}
func (a *App) handleUpdateExamCollaborator(w http.ResponseWriter, r *http.Request) {
	a.updateCollaborator(w, r, a.examSpec())
}
func (a *App) handleRemoveExamCollaborator(w http.ResponseWriter, r *http.Request) {
	a.removeCollaborator(w, r, a.examSpec())
}
func (a *App) handleTransferExamOwnership(w http.ResponseWriter, r *http.Request) {
	a.transferOwnership(w, r, a.examSpec())
}

func (a *App) handleListCourseCollaborators(w http.ResponseWriter, r *http.Request) {
	a.listCollaborators(w, r, a.courseSpec())
}
func (a *App) handleInviteCourseCollaborator(w http.ResponseWriter, r *http.Request) {
	a.inviteCollaborator(w, r, a.courseSpec())
}
func (a *App) handleUpdateCourseCollaborator(w http.ResponseWriter, r *http.Request) {
	a.updateCollaborator(w, r, a.courseSpec())
}
func (a *App) handleRemoveCourseCollaborator(w http.ResponseWriter, r *http.Request) {
	a.removeCollaborator(w, r, a.courseSpec())
}
func (a *App) handleTransferCourseOwnership(w http.ResponseWriter, r *http.Request) {
	a.transferOwnership(w, r, a.courseSpec())
}

func (a *App) handleListBlueprintCollaborators(w http.ResponseWriter, r *http.Request) {
	a.listCollaborators(w, r, a.blueprintSpec())
}
func (a *App) handleInviteBlueprintCollaborator(w http.ResponseWriter, r *http.Request) {
	a.inviteCollaborator(w, r, a.blueprintSpec())
}
func (a *App) handleUpdateBlueprintCollaborator(w http.ResponseWriter, r *http.Request) {
	a.updateCollaborator(w, r, a.blueprintSpec())
}
func (a *App) handleRemoveBlueprintCollaborator(w http.ResponseWriter, r *http.Request) {
	a.removeCollaborator(w, r, a.blueprintSpec())
}
func (a *App) handleTransferBlueprintOwnership(w http.ResponseWriter, r *http.Request) {
	a.transferOwnership(w, r, a.blueprintSpec())
}

const (
	ActionRead   = collabdomain.ActionRead
	ActionWrite  = collabdomain.ActionWrite
	ActionManage = collabdomain.ActionManage
	ActionDelete = collabdomain.ActionDelete
)

// CollabRole is the granted role on a resource.
const (
	RoleOwner           = collabdomain.RoleOwner
	RoleEditor          = collabdomain.RoleEditor
	RoleViewer          = collabdomain.RoleViewer
	RoleSubjectFallback = collabdomain.RoleSubjectFallback
	RoleAdmin           = collabdomain.RoleAdmin
	RoleNone            = collabdomain.RoleNone
)

// isTenantAdmin returns true when the auth context belongs to one of
// the tenant-wide admin roles. These actors override the collaborator
// model on every resource within their tenant. master_admin works
// across tenants; school_admin and academic_admin within their tenant.
func isTenantAdmin(auth *AuthContext) bool {
	if auth == nil {
		return false
	}
	return collabdomain.IsTenantAdmin(auth.Roles)
}

// ResourceAccess describes the highest-priority role the caller has on
// a given resource, plus a boolean per action it implies. Returned by
// the resolver functions and consumed by the require* helpers.
// roleAccess maps a role to its action set. Centralized here so the
// access matrix stays in one place.
func roleAccess(role collabdomain.Role) collabdomain.ResourceAccess {
	return collabdomain.RoleAccess(role)
}

// resolveExamAccess computes the highest-priority role the caller has
// on the given exam. Order: tenant admin > owner > editor > viewer >
// subject institutional fallback > none.
//
// Returns RoleNone if the resource is in a different tenant or does
// not exist; the caller maps that to 404.
func (a *App) resolveExamAccess(
	ctx context.Context, tenantID string, auth *AuthContext, examID string,
) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || examID == "" || auth == nil || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
	}

	return collabmodule.ResolveExamAccess(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, examID)
}

// resolveCourseAccess: same shape as exam, no subject fallback.
func (a *App) resolveCourseAccess(
	ctx context.Context, tenantID string, auth *AuthContext, courseID string,
) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || courseID == "" || auth == nil || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
	}
	return collabmodule.ResolveCourseAccess(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, courseID)
}

// resolveBlueprintAccess: blueprint_templates only. exam_blueprints
// inherit access from their parent exam — see resolveExamAccess.
func (a *App) resolveBlueprintAccess(
	ctx context.Context, tenantID string, auth *AuthContext, templateID string,
) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || templateID == "" || auth == nil || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
	}
	return collabmodule.ResolveBlueprintTemplateAccess(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, templateID)
}

// requireExamAccess gates a handler on the requested action against the
// caller's role on the exam. Writes a 404 (read failure) or 403 (write
// failure when reader-level access exists) on rejection — see ADR-0009
// for why the split.
//
// Returns true when the action is allowed.
func (a *App) requireExamAccess(
	w http.ResponseWriter, r *http.Request, examID string, action collabdomain.AccessAction,
) bool {
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return false
	}
	auth := AuthFromContext(r.Context())
	access, err := a.resolveExamAccess(r.Context(), tenantID, auth, examID)
	if err != nil {
		a.logger.Error("resolve exam access failed", "error", err, "examId", examID)
		writeErrorJSON(w, http.StatusInternalServerError, "access_check_failed",
			"Could not verify exam access", r)
		return false
	}
	return enforceAccess(w, r, access, action, "exam")
}

func (a *App) requireCourseAccess(
	w http.ResponseWriter, r *http.Request, courseID string, action collabdomain.AccessAction,
) bool {
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return false
	}
	auth := AuthFromContext(r.Context())
	access, err := a.resolveCourseAccess(r.Context(), tenantID, auth, courseID)
	if err != nil {
		a.logger.Error("resolve course access failed", "error", err, "courseId", courseID)
		writeErrorJSON(w, http.StatusInternalServerError, "access_check_failed",
			"Could not verify course access", r)
		return false
	}
	return enforceAccess(w, r, access, action, "course")
}

func (a *App) requireBlueprintAccess(
	w http.ResponseWriter, r *http.Request, templateID string, action collabdomain.AccessAction,
) bool {
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return false
	}
	auth := AuthFromContext(r.Context())
	access, err := a.resolveBlueprintAccess(r.Context(), tenantID, auth, templateID)
	if err != nil {
		a.logger.Error("resolve blueprint access failed", "error", err, "templateId", templateID)
		writeErrorJSON(w, http.StatusInternalServerError, "access_check_failed",
			"Could not verify blueprint access", r)
		return false
	}
	return enforceAccess(w, r, access, action, "blueprint")
}

// enforceAccess implements the 404-vs-403 split:
//
//   - No role at all → 404 (resource may exist in another tenant; do not leak).
//   - Has read but lacks the requested action → 403 (caller knows it
//     exists, surface the access shortfall so the AI bot can self-correct).
//   - Has the action → return true silently.
func enforceAccess(
	w http.ResponseWriter, r *http.Request,
	access collabdomain.ResourceAccess, action collabdomain.AccessAction, resourceLabel string,
) bool {
	if access.Allows(action) {
		return true
	}
	if access.CanRead {
		writeErrorJSON(w, http.StatusForbidden, "forbidden",
			fmt.Sprintf("You don't have %s access to this %s", action, resourceLabel), r)
		return false
	}
	writeErrorJSON(w, http.StatusNotFound, "not_found",
		fmt.Sprintf("%s not found", resourceLabel), r)
	return false
}

// canAccessExamReadBatch returns a map[examID]bool indicating which
// exams in `examIDs` the caller can read. Used by list endpoints to
// populate the `canAccess` field per ADR-0009 without doing N+1 round
// trips. Tenant admins always get all true.
func (a *App) canAccessExamReadBatch(
	ctx context.Context, tenantID string, auth *AuthContext, examIDs []string,
) map[string]bool {
	access := a.examAccessBatch(ctx, tenantID, auth, examIDs)
	out := make(map[string]bool, len(access))
	for id, acc := range access {
		out[id] = acc.CanRead
	}
	return out
}

func (a *App) examAccessBatch(
	ctx context.Context, tenantID string, auth *AuthContext, examIDs []string,
) map[string]collabdomain.ResourceAccess {
	out := make(map[string]collabdomain.ResourceAccess, len(examIDs))
	if len(examIDs) == 0 || auth == nil || auth.UserID == "" {
		return out
	}
	if isTenantAdmin(auth) {
		admin := roleAccess(RoleAdmin)
		for _, id := range examIDs {
			out[id] = admin
		}
		return out
	}
	access, err := collabmodule.ExamAccessBatch(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, examIDs)
	if err != nil {
		a.logger.Error("examAccessBatch query failed", "error", err)
		return out
	}
	return access
}

func ptrToString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (a *App) handleCreateQuestion(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	examID := r.PathValue("id")

	// Layered access check (ADR-0009). Replaces prior subject-only gate.
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	auth := AuthFromContext(r.Context())

	var req struct {
		SectionID       *string                      `json:"sectionId"`
		GroupID         *string                      `json:"groupId"`
		StimulusID      *string                      `json:"stimulusId"`
		QuestionType    string                       `json:"questionType"`
		Content         string                       `json:"content"`
		Explanation     string                       `json:"explanation"`
		CorrectAnswer   string                       `json:"correctAnswer"`
		Rubric          json.RawMessage              `json:"rubric"`
		Points          *float64                     `json:"points"`
		SortOrder       *int                         `json:"sortOrder"`
		ScoringMode     string                       `json:"scoringMode"`
		WrongPenaltyPct *float64                     `json:"wrongPenaltyPct"`
		ShuffleOpts     *bool                        `json:"shuffleOptionsOverride"`
		BlueprintSlotID *string                      `json:"blueprintSlotId"`
		ForceLink       bool                         `json:"forceLink"`
		Options         []examsmodule.QuestionOption `json:"options"`
		// Phase 9.8 — inline kisi-kisi metadata. When uses_kisi_kisi=true
		// and no slot is supplied we auto-create one carrying these
		// pedagogical fields. When a slot is supplied these are written
		// through to the slot row in the same transaction.
		CompetencyCode        *string `json:"competencyCode"`
		CompetencyDescription *string `json:"competencyDescription"`
		Materi                *string `json:"materi"`
		Indikator             *string `json:"indikator"`
		CognitiveLevel        *string `json:"cognitiveLevel"`
		Difficulty            *string `json:"difficulty"`
		CPElementID           *string `json:"cpElementId"`
		CapaianPembelajaran   *string `json:"capaianPembelajaran"`
		ElemenCP              *string `json:"elemenCp"`
		TujuanPembelajaran    *string `json:"tujuanPembelajaran"`
		MateriPokok           *string `json:"materiPokok"`
		Kelas                 *string `json:"kelas"`
		Semester              *string `json:"semester"`
		IndikatorSoal         *string `json:"indikatorSoal"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if errs := examsmodule.ValidateQuestionPayload(req.QuestionType, req.Content, req.ScoringMode, req.Options); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(slotPayload{
		CPElementID:         req.CPElementID,
		CapaianPembelajaran: req.CapaianPembelajaran,
		ElemenCP:            req.ElemenCP,
		TujuanPembelajaran:  req.TujuanPembelajaran,
		MateriPokok:         req.MateriPokok,
		Kelas:               req.Kelas,
		Semester:            req.Semester,
		IndikatorSoal:       req.IndikatorSoal,
		CognitiveLevel:      req.CognitiveLevel,
		Difficulty:          req.Difficulty,
		QuestionType:        &req.QuestionType,
		Points:              req.Points,
	})); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	// Section is mandatory (Phase 9.8). Fall back to the exam's first
	// section when the client does not specify one — belt-and-suspenders
	// for older clients that haven't migrated to the new canvas.
	if req.SectionID == nil || *req.SectionID == "" {
		fallback, err := examsmodule.FirstSectionID(r.Context(), a.db, tenantID, examID)
		if err != nil {
			writeValidationError(w, map[string]string{
				"sectionId": "Exam has no sections; create one before adding questions",
			}, r)
			return
		}
		req.SectionID = &fallback
	}
	// Validate the section actually belongs to this exam (and tenant).
	if errs := examsmodule.ValidateSectionForExam(r.Context(), a.db, tenantID, examID, *req.SectionID); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	// Stimulus axis is mutex (ADR-0012). A question carries a stimulus
	// through stimulus_id (direct) OR group_id (group-mediated snapshot),
	// never both. The DB has a CHECK constraint as defence in depth; here
	// we surface a structured 422 instead of letting the constraint hit.
	hasStimulus := req.StimulusID != nil && *req.StimulusID != ""
	hasGroup := req.GroupID != nil && *req.GroupID != ""
	if hasStimulus && hasGroup {
		writeValidationError(w, map[string]string{
			"stimulusId": "Cannot set both stimulusId and groupId; pick one",
		}, r)
		return
	}
	if hasStimulus {
		if errs := examsmodule.ValidateStimulusForExam(r.Context(), a.db, tenantID, examID, *req.StimulusID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}
	if hasGroup {
		if errs := examsmodule.ValidateGroupForExam(r.Context(), a.db, tenantID, examID, *req.GroupID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// Kisi-kisi axis (ADR-0012, refined Phase 9.8). When uses_kisi_kisi=true:
	//
	//   - If the request points at an existing slot, validate it.
	//   - Otherwise we auto-create a slot below carrying the inline
	//     pedagogical fields. The blueprint itself is auto-created via
	//     ensureExamBlueprint when missing. This replaces the old
	//     "must load template before authoring" gate.
	//
	// When uses_kisi_kisi=false the link is optional and we leave the
	// behaviour untouched.
	usesKisiKisi, err := examsmodule.LoadExamUsesKisiKisi(r.Context(), a.db, tenantID, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "exam_lookup_failed", "Could not load exam state", r)
		return
	}
	if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
		if errs := examsmodule.ValidateSlotForExam(r.Context(), a.db, tenantID, examID, *req.BlueprintSlotID, req.ForceLink, ""); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	points := 1.0
	if req.Points != nil {
		points = *req.Points
	}
	scoringMode := req.ScoringMode
	if scoringMode == "" {
		scoringMode = "correct_all"
	}
	sortOrder := 0
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	} else {
		sortOrder = examsmodule.ResolveQuestionPosition(
			r.Context(), a.db,
			examID,
			ptrToString(req.SectionID),
			ptrToString(req.GroupID),
		)
	}
	contentHash := questionsdomain.HashContent(req.Content)

	// Block duplicate question content within the same exam (committed rows).
	if examsmodule.QuestionContentExists(r.Context(), a.db, examID, contentHash) {
		writeValidationError(w, map[string]string{
			"content": "A question with the same text already exists in this exam",
		}, r)
		return
	}

	result, err := examsmodule.ExecuteCreateQuestionTransaction(r.Context(), a.db, func(tx *sql.Tx) (examsmodule.CreateQuestionTxResult, error) {
		// Auto-blueprint + auto-slot path (Phase 9.8). When the exam tracks
		// kisi-kisi but the request does not point at an existing slot, we
		// ensure a blueprint exists and append a new slot carrying the
		// inline metadata fields. The newly-minted slot id is then used as
		// the question's binding.
		slotIDForInsert := ""
		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
			slotIDForInsert = *req.BlueprintSlotID
		} else if usesKisiKisi {
			blueprintID, berr := blueprintsmodule.EnsureExamBlueprint(r.Context(), tx, tenantID, examID)
			if berr != nil {
				return examsmodule.CreateQuestionTxResult{}, berr
			}
			newSlotID, serr := blueprintsmodule.AppendExamBlueprintSlot(r.Context(), tx, blueprintID, toDomainSlotPayload(slotPayload{
				CPElementID:         req.CPElementID,
				CapaianPembelajaran: req.CapaianPembelajaran,
				ElemenCP:            req.ElemenCP,
				TujuanPembelajaran:  req.TujuanPembelajaran,
				MateriPokok:         req.MateriPokok,
				Kelas:               req.Kelas,
				Semester:            req.Semester,
				IndikatorSoal:       req.IndikatorSoal,
				CognitiveLevel:      req.CognitiveLevel,
				Difficulty:          req.Difficulty,
				QuestionType:        &req.QuestionType,
				Points:              &points,
			}))
			if serr != nil {
				return examsmodule.CreateQuestionTxResult{}, serr
			}
			slotIDForInsert = newSlotID
		}

		id, err := examsmodule.InsertQuestion(r.Context(), tx, examsmodule.CreateQuestionRow{
			TenantID: tenantID, ExamID: examID, SectionID: ptrToString(req.SectionID), QuestionType: req.QuestionType,
			Content: req.Content, Explanation: req.Explanation, CorrectAnswer: req.CorrectAnswer, Rubric: string(req.Rubric),
			Points: points, SortOrder: sortOrder, ScoringMode: scoringMode, WrongPenaltyPct: req.WrongPenaltyPct,
			ShuffleOpts: req.ShuffleOpts, ContentHash: contentHash, ContentNorm: questionsdomain.NormalizeQuestionContent(req.Content),
			CreatedBy: auth.UserID, BlueprintSlotID: slotIDForInsert, StimulusID: ptrToString(req.StimulusID), GroupID: ptrToString(req.GroupID),
		})
		if err != nil {
			return examsmodule.CreateQuestionTxResult{}, err
		}

		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" && req.ForceLink {
			if err := examsmodule.ClearOtherQuestionSlotLinks(r.Context(), tx, *req.BlueprintSlotID, id); err != nil {
				return examsmodule.CreateQuestionTxResult{}, err
			}
		}

		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
			inlinePatch := slotPayload{CPElementID: req.CPElementID, CapaianPembelajaran: req.CapaianPembelajaran, ElemenCP: req.ElemenCP, TujuanPembelajaran: req.TujuanPembelajaran, MateriPokok: req.MateriPokok, Kelas: req.Kelas, Semester: req.Semester, IndikatorSoal: req.IndikatorSoal, CognitiveLevel: req.CognitiveLevel, Difficulty: req.Difficulty}
			if blueprintdomain.HasSlotPayloadMetadata(toDomainSlotPayload(inlinePatch)) {
				if _, err := blueprintsmodule.UpdateExamBlueprintSlot(r.Context(), tx, *req.BlueprintSlotID, toDomainSlotPayload(inlinePatch)); err != nil {
					return examsmodule.CreateQuestionTxResult{}, err
				}
			}
		}

		if err := examsmodule.InsertQuestionOptions(r.Context(), tx, tenantID, id, examsmodule.OptionReplacementsFromQuestionOptions(req.Options)); err != nil {
			return examsmodule.CreateQuestionTxResult{}, err
		}
		return examsmodule.CreateQuestionTxResult{QuestionID: id, SlotID: slotIDForInsert}, nil
	})
	if err != nil {
		a.logger.Error("create question failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create question", r)
		return
	}
	id := result.QuestionID
	slotIDForInsert := result.SlotID

	a.audit(r.Context(), &tenantID, auth.UserID, "questions.create", "exam_question", id, r)
	resp := map[string]any{"id": id}
	if slotIDForInsert != "" {
		resp["slotId"] = slotIDForInsert
		a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.slot_filled", "exam_blueprint_slot", slotIDForInsert, r)
	}
	writeJSON(w, http.StatusCreated, resp)
}

// --- Update question ---

// handleCreateQuestionFromSlot is the slot-first authoring entry point
// (ADR-0011). It mirrors handleCreateQuestion but the slot's
// pedagogical metadata (questionType, points) is the source of truth
// when not overridden in the body, and the link is established in the
// same transaction.
//
// Body: { slotId, content, explanation?, correctAnswer?, rubric?,
//
//	points?, scoringMode?, wrongPenaltyPct?, options?,
//	questionType? (override; defaults to slot's), forceLink? }

// From exams_access_helpers.go

func toExamsAuth(auth *AuthContext) examsmodule.AuthContext {
	if auth == nil {
		return examsmodule.AuthContext{}
	}
	return examsmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}
}

func hashContentValue(content *string) string {
	if content == nil {
		return ""
	}
	return questionsdomain.HashContent(*content)
}

func normalizeQuestionContentValue(content *string) string {
	if content == nil {
		return ""
	}
	return questionsdomain.NormalizeQuestionContent(*content)
}

func (a *App) handleUpdateQuestion(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	qid := r.PathValue("questionId")

	auth := AuthFromContext(r.Context())
	examID, ok := examsmodule.NewHandler(a.examModuleDeps()).RequireQuestionWriteAccess(w, r, tenantID, toExamsAuth(auth), qid)
	if !ok {
		return
	}

	var req struct {
		SectionID       *string                       `json:"sectionId"`
		GroupID         *string                       `json:"groupId"`
		StimulusID      *string                       `json:"stimulusId"`
		QuestionType    *string                       `json:"questionType"`
		Content         *string                       `json:"content"`
		Explanation     *string                       `json:"explanation"`
		CorrectAnswer   *string                       `json:"correctAnswer"`
		Rubric          *json.RawMessage              `json:"rubric"`
		Points          *float64                      `json:"points"`
		SortOrder       *int                          `json:"sortOrder"`
		ScoringMode     *string                       `json:"scoringMode"`
		WrongPenaltyPct *float64                      `json:"wrongPenaltyPct"`
		ShuffleOpts     *bool                         `json:"shuffleOptionsOverride"`
		BlueprintSlotID *string                       `json:"blueprintSlotId"`
		ForceLink       bool                          `json:"forceLink"`
		Options         *[]examsmodule.QuestionOption `json:"options"`
		// Phase 9.8 — inline kisi-kisi metadata writes through to the
		// bound slot. Frontend gates whether these fields are editable
		// (template-locked vs auto-blueprint).
		CompetencyCode        *string `json:"competencyCode"`
		CompetencyDescription *string `json:"competencyDescription"`
		Materi                *string `json:"materi"`
		Indikator             *string `json:"indikator"`
		CognitiveLevel        *string `json:"cognitiveLevel"`
		Difficulty            *string `json:"difficulty"`
		CPElementID           *string `json:"cpElementId"`
		CapaianPembelajaran   *string `json:"capaianPembelajaran"`
		ElemenCP              *string `json:"elemenCp"`
		TujuanPembelajaran    *string `json:"tujuanPembelajaran"`
		MateriPokok           *string `json:"materiPokok"`
		Kelas                 *string `json:"kelas"`
		Semester              *string `json:"semester"`
		IndikatorSoal         *string `json:"indikatorSoal"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(slotPayload{
		CPElementID:         req.CPElementID,
		CapaianPembelajaran: req.CapaianPembelajaran,
		ElemenCP:            req.ElemenCP,
		TujuanPembelajaran:  req.TujuanPembelajaran,
		MateriPokok:         req.MateriPokok,
		Kelas:               req.Kelas,
		Semester:            req.Semester,
		IndikatorSoal:       req.IndikatorSoal,
		CognitiveLevel:      req.CognitiveLevel,
		Difficulty:          req.Difficulty,
		QuestionType:        req.QuestionType,
		Points:              req.Points,
	})); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	// Kisi-kisi axis (ADR-0012). When uses_kisi_kisi=true the caller
	// cannot null out blueprint_slot_id without first toggling kisi-kisi
	// off. New slot bindings must validate against the exam's blueprint.
	usesKisiKisi, err := examsmodule.LoadExamUsesKisiKisi(r.Context(), a.db, tenantID, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "exam_lookup_failed", "Could not load exam state", r)
		return
	}
	if req.BlueprintSlotID != nil {
		if *req.BlueprintSlotID == "" {
			if usesKisiKisi {
				writeValidationError(w, map[string]string{
					"blueprintSlotId": "Cannot clear slot link while exam uses kisi-kisi",
				}, r)
				return
			}
		} else {
			if errs := examsmodule.ValidateSlotForExam(r.Context(), a.db, tenantID, examID, *req.BlueprintSlotID, req.ForceLink, qid); len(errs) > 0 {
				writeValidationError(w, errs, r)
				return
			}
		}
	}

	// Stimulus axis (ADR-0012) — mutex on update too. We compute the
	// post-state using current row values when the patch omits a field.
	stimGroupState, err := examsmodule.LoadQuestionStimulusGroup(r.Context(), a.db, tenantID, qid)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	effStimulus := ""
	if stimGroupState.StimulusID.Valid {
		effStimulus = stimGroupState.StimulusID.String
	}
	if req.StimulusID != nil {
		effStimulus = *req.StimulusID
	}
	effGroup := ""
	if stimGroupState.GroupID.Valid {
		effGroup = stimGroupState.GroupID.String
	}
	if req.GroupID != nil {
		effGroup = *req.GroupID
	}
	if effStimulus != "" && effGroup != "" {
		writeValidationError(w, map[string]string{
			"stimulusId": "Cannot set both stimulusId and groupId; pick one",
		}, r)
		return
	}
	if req.StimulusID != nil && *req.StimulusID != "" {
		if errs := examsmodule.ValidateStimulusForExam(r.Context(), a.db, tenantID, examID, *req.StimulusID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}
	if req.GroupID != nil && *req.GroupID != "" {
		if errs := examsmodule.ValidateGroupForExam(r.Context(), a.db, tenantID, examID, *req.GroupID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// Load current question type + content for post-state validation and
	// duplicate-on-update checks.
	questionState, err := examsmodule.LoadQuestionState(r.Context(), a.db, tenantID, qid)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	curType, curContent, curScoringMode := questionState.Type, questionState.Content, questionState.ScoringMode

	// Validate optional section reassignment belongs to the same exam/tenant
	// (unless cleared). Without this check, a malicious caller can move a
	// question into an unrelated section by guessing UUIDs.
	if req.SectionID != nil && *req.SectionID != "" {
		if errs := examsmodule.ValidateSectionForExam(r.Context(), a.db, tenantID, examID, *req.SectionID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// If options are provided in the patch, run the type-specific validation
	// against the post-state and check for duplicate content within the exam.
	effectiveContent := curContent
	if req.Content != nil {
		effectiveContent = *req.Content
	}
	effectiveScoringMode := curScoringMode
	if req.ScoringMode != nil {
		effectiveScoringMode = *req.ScoringMode
	}
	effectiveType := curType
	if req.QuestionType != nil && *req.QuestionType != "" {
		// QuestionType is locked when bound to a template slot.
		slotID, _ := examsmodule.LoadQuestionSlotID(r.Context(), a.db, tenantID, qid)
		locked, lockErr := blueprintsmodule.IsTemplateSlotLocked(r.Context(), a.db, tenantID, slotID.String)
		if slotID.Valid && slotID.String != "" && lockErr == nil && locked && *req.QuestionType != curType {
			writeValidationError(w, map[string]string{
				"questionType": "Type is locked from template; unlink the slot first",
			}, r)
			return
		}
		switch *req.QuestionType {
		case "multiple_choice", "true_false", "short_answer", "essay":
			effectiveType = *req.QuestionType
		default:
			writeValidationError(w, map[string]string{
				"questionType": "Unsupported question type",
			}, r)
			return
		}
	}
	if req.Options != nil {
		if errs := examsmodule.ValidateQuestionPayload(effectiveType, effectiveContent, effectiveScoringMode, *req.Options); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	} else if req.Content != nil || req.ScoringMode != nil || req.QuestionType != nil {
		// No new options supplied. Validate against existing options so a
		// content/scoringMode/questionType patch alone cannot break invariants.
		existingOptions := examsmodule.NewHandler(a.examModuleDeps()).LoadOptions(r, qid)
		if errs := examsmodule.ValidateQuestionPayload(effectiveType, effectiveContent, effectiveScoringMode, existingOptions); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// Duplicate-on-update: if content is changing, ensure no other question
	// in this exam has the same content_hash.
	if req.Content != nil {
		newHash := questionsdomain.HashContent(*req.Content)
		if examsmodule.QuestionContentDuplicateExists(r.Context(), a.db, tenantID, examID, newHash, qid) {
			writeValidationError(w, map[string]string{
				"content": "Another question with the same text already exists in this exam",
			}, r)
			return
		}
	}

	// Validate scoringMode enum. The DB has CHECK constraints but surfacing
	// a structured field error is friendlier than a 500.
	if req.ScoringMode != nil {
		switch *req.ScoringMode {
		case "", "correct_all", "correct_one", "percentage":
		default:
			writeValidationError(w, map[string]string{
				"scoringMode": "Invalid scoring mode",
			}, r)
			return
		}
	}
	if req.WrongPenaltyPct != nil {
		if *req.WrongPenaltyPct < 0 || *req.WrongPenaltyPct > 1 {
			writeValidationError(w, map[string]string{
				"wrongPenaltyPct": "Must be between 0 and 1",
			}, r)
			return
		}
	}

	q, args := examsmodule.BuildQuestionUpdateSQL(qid, tenantID, examsmodule.QuestionUpdatePatch{
		SectionID:       req.SectionID,
		GroupID:         req.GroupID,
		StimulusID:      req.StimulusID,
		QuestionType:    req.QuestionType,
		EffectiveType:   effectiveType,
		CurrentType:     curType,
		Content:         req.Content,
		ContentHash:     hashContentValue(req.Content),
		ContentNorm:     normalizeQuestionContentValue(req.Content),
		Explanation:     req.Explanation,
		CorrectAnswer:   req.CorrectAnswer,
		Rubric:          req.Rubric,
		Points:          req.Points,
		SortOrder:       req.SortOrder,
		ScoringMode:     req.ScoringMode,
		WrongPenaltyPct: req.WrongPenaltyPct,
		ShuffleOpts:     req.ShuffleOpts,
		BlueprintSlotID: req.BlueprintSlotID,
	})

	if len(args) == 0 && req.Options == nil && req.SectionID == nil && req.BlueprintSlotID == nil && req.StimulusID == nil && req.GroupID == nil &&
		req.CPElementID == nil && req.CapaianPembelajaran == nil && req.ElemenCP == nil && req.TujuanPembelajaran == nil &&
		req.MateriPokok == nil && req.Kelas == nil && req.Semester == nil && req.IndikatorSoal == nil &&
		req.CognitiveLevel == nil && req.Difficulty == nil {
		writeJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "no_change"})
		return
	}

	txResult, err := examsmodule.ExecuteUpdateQuestionTransaction(r.Context(), a.db, func(tx *sql.Tx) (examsmodule.UpdateQuestionTxResult, error) {
		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" && req.ForceLink {
			if err := examsmodule.ClearOtherQuestionSlotLinks(r.Context(), tx, *req.BlueprintSlotID, qid); err != nil {
				return examsmodule.UpdateQuestionTxResult{}, err
			}
		}
		if err := examsmodule.ExecuteQuestionUpdate(r.Context(), tx, q, args...); err != nil {
			return examsmodule.UpdateQuestionTxResult{}, err
		}
		if req.Options != nil {
			if err := examsmodule.ReplaceQuestionOptions(r.Context(), tx, tenantID, qid, examsmodule.OptionReplacementsFromQuestionOptions(*req.Options)); err != nil {
				return examsmodule.UpdateQuestionTxResult{}, err
			}
		}
		slotPatch := slotPayload{CPElementID: req.CPElementID, CapaianPembelajaran: req.CapaianPembelajaran, ElemenCP: req.ElemenCP, TujuanPembelajaran: req.TujuanPembelajaran, MateriPokok: req.MateriPokok, Kelas: req.Kelas, Semester: req.Semester, IndikatorSoal: req.IndikatorSoal, CognitiveLevel: req.CognitiveLevel, Difficulty: req.Difficulty}
		if blueprintdomain.HasSlotPayloadMetadata(toDomainSlotPayload(slotPatch)) {
			effectiveSlotID := examsmodule.ResolveQuestionSlotID(r.Context(), tx, tenantID, qid, req.BlueprintSlotID)
			if effectiveSlotID != "" {
				updated, err := blueprintsmodule.UpdateExamBlueprintSlot(r.Context(), tx, effectiveSlotID, toDomainSlotPayload(slotPatch))
				if err != nil {
					return examsmodule.UpdateQuestionTxResult{}, err
				}
				return examsmodule.UpdateQuestionTxResult{SlotID: effectiveSlotID, SlotUpdated: updated}, nil
			}
		}
		return examsmodule.UpdateQuestionTxResult{}, nil
	})
	if err != nil {
		a.logger.Error("update question failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update question", r)
		return
	}
	if txResult.SlotUpdated {
		a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.slot_updated", "exam_blueprint_slot", txResult.SlotID, r)
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "questions.update", "exam_question", qid, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "updated"})
}

// --- Delete question ---

// From blueprint_slots_create_types.go

type agentCreateBlueprintSlotsArgs struct {
	ExamID      string                               `json:"examId"`
	Topic       string                               `json:"topic,omitempty"`
	Slots       []questionsdomain.BlueprintSlotDraft `json:"slots"`
	Warnings    []string                             `json:"warnings,omitempty"`
	CPStatus    string                               `json:"cpStatus,omitempty"`
	CPSource    string                               `json:"cpSource,omitempty"`
	Confirmable bool                                 `json:"confirmable"`
}

// From blueprint_slot_edit_types.go

type agentEditBlueprintSlotArgs struct {
	SlotID      string      `json:"slotId"`
	Instruction string      `json:"instruction,omitempty"`
	Before      slotPayload `json:"before"`
	After       slotPayload `json:"after"`
}

type blueprintSlotAIEditResponse struct {
	ProposalID string                      `json:"proposalId"`
	Workflow   orchestrator.Workflow       `json:"workflow"`
	Before     slotPayload                 `json:"before"`
	After      slotPayload                 `json:"after"`
	Diff       []orchestrator.SlotEditDiff `json:"diff"`
	Warnings   []string                    `json:"warnings,omitempty"`
	Preview    string                      `json:"preview"`
}

// Blueprint slots — the structural definition of an assessment unit.
// Per ADR-0010, slots exist in two parallel tables:
//
//   blueprint_template_slots — owned by a blueprint_template (library)
//   exam_blueprint_slots     — cloned snapshot owned by exam_blueprints
//
// Mutation patterns differ:
//   - Template slots are edited in the library before any clone
//   - Exam slots can be edited only while the exam_blueprint is 'draft'
//     (locked once the parent exam is published)
//
// Both share the same field shape (competency, level, difficulty, type,
// points, AKM dimensions, optional stimulus_id), so we share validation
// and SET-clause assembly. The parent table is supplied at the handler
// boundary.

func (a *App) registerBlueprintSlotRoutes(mux *http.ServeMux) {
	// Template slots
	mux.HandleFunc("GET /api/v1/blueprint-templates/{id}/slots", a.handleListTemplateSlots)
	mux.HandleFunc("POST /api/v1/blueprint-templates/{id}/slots", a.handleCreateTemplateSlot)
	mux.HandleFunc("POST /api/v1/blueprint-templates/{id}/slots/bulk", a.handleBulkAddTemplateSlots)
	mux.HandleFunc("PATCH /api/v1/blueprint-template-slots/{slotId}", a.handleUpdateTemplateSlot)
	mux.HandleFunc("DELETE /api/v1/blueprint-template-slots/{slotId}", a.handleDeleteTemplateSlot)

	// Exam blueprint slots (mutate the cloned snapshot inside an exam)
	mux.HandleFunc("GET /api/v1/exams/{id}/blueprint", a.handleGetExamBlueprint)
	mux.HandleFunc("GET /api/v1/exams/{id}/blueprint/slots", a.handleListExamBlueprintSlots)
	mux.HandleFunc("GET /api/v1/exams/{id}/slots-with-questions", a.handleListSlotsWithQuestions)
	mux.HandleFunc("POST /api/v1/exams/{id}/blueprint/slots", a.handleCreateExamBlueprintSlot)
	mux.HandleFunc("PATCH /api/v1/exam-blueprint-slots/{slotId}", a.handleUpdateExamBlueprintSlot)
	mux.HandleFunc("DELETE /api/v1/exam-blueprint-slots/{slotId}", a.handleDeleteExamBlueprintSlot)
	mux.HandleFunc("PATCH /api/v1/exam-blueprint-slots/{slotId}/assign-question", a.handleAssignQuestionToSlot)
}

func slotPayloadComparableInputFromApp(p slotPayload) orchestrator.SlotPayloadComparableInput {
	return orchestrator.SlotPayloadComparableInputFromPointers(p.CapaianPembelajaran, p.ElemenCP, p.TujuanPembelajaran, p.MateriPokok, p.CognitiveLevel, p.Difficulty, p.IndikatorSoal, p.QuestionType)
}

type slotPayload struct {
	Position              *int     `json:"position,omitempty"`
	CompetencyID          *string  `json:"competencyId,omitempty"`
	CompetencyCode        *string  `json:"competencyCode,omitempty"`
	CompetencyDescription *string  `json:"competencyDescription,omitempty"`
	Materi                *string  `json:"materi,omitempty"`
	Indikator             *string  `json:"indikator,omitempty"`
	CognitiveLevel        *string  `json:"cognitiveLevel,omitempty"`
	Difficulty            *string  `json:"difficulty,omitempty"`
	QuestionType          *string  `json:"questionType,omitempty"`
	Points                *float64 `json:"points,omitempty"`
	StimulusID            *string  `json:"stimulusId,omitempty"`
	CPElementID           *string  `json:"cpElementId,omitempty"`
	CapaianPembelajaran   *string  `json:"capaianPembelajaran,omitempty"`
	ElemenCP              *string  `json:"elemenCp,omitempty"`
	TujuanPembelajaran    *string  `json:"tujuanPembelajaran,omitempty"`
	MateriPokok           *string  `json:"materiPokok,omitempty"`
	Kelas                 *string  `json:"kelas,omitempty"`
	Semester              *string  `json:"semester,omitempty"`
	IndikatorSoal         *string  `json:"indikatorSoal,omitempty"`
}

// validateSlot returns a (fields, ok) tuple for slot payloads.
func validateSlot(p slotPayload, isCreate bool) map[string]string {
	_ = isCreate // reserved for create-only checks
	return blueprintdomain.ValidateMerdekaSlotPayload(toDomainSlotPayload(p))
}

func toDomainSlotPayload(p slotPayload) blueprintdomain.SlotPayload {
	return blueprintdomain.SlotPayload{
		Position: p.Position, CompetencyID: p.CompetencyID, CompetencyCode: p.CompetencyCode,
		CompetencyDescription: p.CompetencyDescription, Materi: p.Materi, Indikator: p.Indikator,
		CognitiveLevel: p.CognitiveLevel, Difficulty: p.Difficulty, QuestionType: p.QuestionType, Points: p.Points,
		StimulusID: p.StimulusID, CPElementID: p.CPElementID, CapaianPembelajaran: p.CapaianPembelajaran,
		ElemenCP: p.ElemenCP, TujuanPembelajaran: p.TujuanPembelajaran, MateriPokok: p.MateriPokok,
		Kelas: p.Kelas, Semester: p.Semester, IndikatorSoal: p.IndikatorSoal,
	}
}

func fromDomainSlotPayload(p blueprintdomain.SlotPayload) slotPayload {
	return slotPayload{
		Position: p.Position, CompetencyID: p.CompetencyID, CompetencyCode: p.CompetencyCode,
		CompetencyDescription: p.CompetencyDescription, Materi: p.Materi, Indikator: p.Indikator,
		CognitiveLevel: p.CognitiveLevel, Difficulty: p.Difficulty, QuestionType: p.QuestionType, Points: p.Points,
		StimulusID: p.StimulusID, CPElementID: p.CPElementID, CapaianPembelajaran: p.CapaianPembelajaran,
		ElemenCP: p.ElemenCP, TujuanPembelajaran: p.TujuanPembelajaran, MateriPokok: p.MateriPokok,
		Kelas: p.Kelas, Semester: p.Semester, IndikatorSoal: p.IndikatorSoal,
	}
}

// =========================================================================
// Template slot handlers
// =========================================================================

func (a *App) handleListTemplateSlots(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	templateID := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, templateID, ActionRead) {
		return
	}
	out, err := blueprintsmodule.ListTemplateSlots(r.Context(), a.db, templateID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load slots", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (a *App) handleCreateTemplateSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	templateID := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, templateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(p)); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	pos := orchestrator.DefaultInt(p.Position, blueprintsmodule.NextSlotPosition(r.Context(), a.db, "blueprint_template_slots", "template_id", templateID))
	id, err := blueprintsmodule.InsertSlot(r.Context(), a.db, "blueprint_template_slots", "template_id", templateID, pos, toDomainSlotPayload(p))
	if err != nil {
		a.logger.Error("create template slot failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed",
			"Could not create slot", r)
		return
	}

	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", templateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.slot_added", "blueprint_template_slot", id, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "position": pos})
}

func (a *App) handleBulkAddTemplateSlots(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	templateID := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, templateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var req struct {
		Slots []slotPayload `json:"slots"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if len(req.Slots) == 0 {
		writeValidationError(w, map[string]string{"slots": "At least one slot is required"}, r)
		return
	}
	if len(req.Slots) > 200 {
		writeValidationError(w, map[string]string{"slots": "Maximum 200 slots per bulk request"}, r)
		return
	}

	// Validate every payload first so we don't leave a half-inserted set.
	for i, p := range req.Slots {
		if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
			return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
		}, tenantID, toDomainSlotPayload(p)); len(errs) > 0 {
			fields := map[string]string{"slots": "Invalid slot at index " + strconv.Itoa(i) + ": see field errors"}
			for k, v := range errs {
				fields["slots."+strconv.Itoa(i)+"."+k] = v
			}
			writeValidationError(w, fields, r)
			return
		}
	}

	domainSlots := make([]blueprintdomain.SlotPayload, 0, len(req.Slots))
	for _, p := range req.Slots {
		domainSlots = append(domainSlots, toDomainSlotPayload(p))
	}
	result, err := blueprintsmodule.BulkInsertSlots(r.Context(), a.db, blueprintsmodule.BulkInsertSlotsInput{Table: "blueprint_template_slots", ParentCol: "template_id", ParentID: templateID, Slots: domainSlots})
	if err != nil {
		a.logger.Error("bulk slot insert failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not insert slots", r)
		return
	}
	ids := result.IDs

	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", templateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.slots_bulk_added", "blueprint_template", templateID, r)
	writeJSON(w, http.StatusCreated, map[string]any{"ids": ids, "count": len(ids)})
}

func (a *App) handleUpdateTemplateSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")

	// Resolve parent template + tenant for access check
	parent, err := blueprintsmodule.ResolveTemplateSlotParent(r.Context(), a.db, slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	if !a.requireBlueprintAccess(w, r, parent.TemplateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	currentPayload, err := blueprintsmodule.LoadSlotPayload(r.Context(), a.db, "blueprint_template_slots", slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	current := fromDomainSlotPayload(currentPayload)
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, parent.TenantID, blueprintdomain.MergeSlotPayload(toDomainSlotPayload(current), toDomainSlotPayload(p))); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	updated, err := blueprintsmodule.UpdateSlot(r.Context(), a.db, "blueprint_template_slots", slotID, toDomainSlotPayload(p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update slot", r)
		return
	}
	if !updated {
		writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "no_change"})
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", parent.TemplateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &parent.TenantID, auth.UserID,
		"blueprint_templates.slot_updated", "blueprint_template_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "updated"})
}

func (a *App) handleDeleteTemplateSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")

	parent, err := blueprintsmodule.ResolveTemplateSlotParent(r.Context(), a.db, slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	if !a.requireBlueprintAccess(w, r, parent.TemplateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	if err := blueprintsmodule.DeleteTemplateSlot(r.Context(), a.db, slotID); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed",
			"Could not delete slot", r)
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", parent.TemplateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &parent.TenantID, auth.UserID,
		"blueprint_templates.slot_deleted", "blueprint_template_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "deleted"})
}

// handleListSlotsWithQuestions powers the slot-first canvas (ADR-0012).
// Returns every slot for an exam plus the linked question's content +
// type + points + stimulus/group summaries, ordered by slot position.
// Questions that have no blueprint binding are returned in the
// `unlinked` array so the canvas can render an "Unlinked Questions"
// section at the bottom.
//
// Response also carries the blueprint header (curriculum, blueprint
// type) so the frontend can render AKM-aware labels without a separate
// blueprint fetch.
//
// Response shape:
//
//	{
//	  "blueprintType": "reguler" | null,
//	  "slots": [{ slot fields..., question: {...} | null }],
//	  "unlinked": [{ id, content, questionType, points, sortOrder,
//	                 stimulus?, group? }],
//	  "coverage": { filled, total }
//	}
func (a *App) handleListSlotsWithQuestions(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:read") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	result, err := blueprintsmodule.ListSlotsWithQuestions(r.Context(), a.db, examID, tenantID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load slots with questions", r)
		return
	}
	resp := map[string]any{
		"slots":    result.Slots,
		"unlinked": result.Unlinked,
		"coverage": map[string]int{
			"filled": result.Filled,
			"total":  len(result.Slots),
		},
	}
	if result.SourceTemplateID != nil {
		resp["sourceTemplateId"] = *result.SourceTemplateID
	}
	writeJSON(w, http.StatusOK, resp)
}

// =========================================================================
// Exam blueprint slot handlers
// =========================================================================

func (a *App) handleGetExamBlueprint(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	bp, err := blueprintsmodule.LoadExamBlueprint(r.Context(), a.db, examID, tenantID)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]any{"blueprint": nil})
		return
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load exam blueprint", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"blueprint": bp})
}

func (a *App) handleListExamBlueprintSlots(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}

	out, err := blueprintsmodule.ListExamBlueprintSlots(r.Context(), a.db, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load slots", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (a *App) handleCreateExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	ref, err := blueprintsmodule.ResolveExamBlueprint(r.Context(), a.db, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found",
			"Exam has no blueprint. Create or clone one first.", r)
		return
	}
	if ref.Status == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked (parent exam is published)", r)
		return
	}

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(p)); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	pos := orchestrator.DefaultInt(p.Position, blueprintsmodule.NextSlotPosition(r.Context(), a.db, "exam_blueprint_slots", "exam_blueprint_id", ref.BlueprintID))
	id, err := blueprintsmodule.InsertSlot(r.Context(), a.db, "exam_blueprint_slots", "exam_blueprint_id", ref.BlueprintID, pos, toDomainSlotPayload(p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed",
			"Could not create slot", r)
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "exam_blueprints", "exam_blueprint_slots",
		"exam_blueprint_id", ref.BlueprintID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_added", "exam_blueprint_slot", id, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "position": pos})
}

func (a *App) handleUpdateExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")
	examID, blueprintID, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked (parent exam is published)", r)
		return
	}

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	currentPayload, err := blueprintsmodule.LoadSlotPayload(r.Context(), a.db, "exam_blueprint_slots", slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	current := fromDomainSlotPayload(currentPayload)
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, blueprintdomain.MergeSlotPayload(toDomainSlotPayload(current), toDomainSlotPayload(p))); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	updated, err := blueprintsmodule.UpdateSlot(r.Context(), a.db, "exam_blueprint_slots", slotID, toDomainSlotPayload(p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update slot", r)
		return
	}
	if !updated {
		writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "no_change"})
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "exam_blueprints", "exam_blueprint_slots",
		"exam_blueprint_id", blueprintID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_updated", "exam_blueprint_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "updated"})
}

func (a *App) handleDeleteExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")
	examID, blueprintID, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked", r)
		return
	}
	if err := blueprintsmodule.DeleteExamBlueprintSlot(r.Context(), a.db, slotID); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed",
			"Could not delete slot", r)
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "exam_blueprints", "exam_blueprint_slots",
		"exam_blueprint_id", blueprintID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_deleted", "exam_blueprint_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "deleted"})
}

// handleAssignQuestionToSlot atomically links a question to a slot,
// unlinking any prior question from the same slot. Per ADR-0010 atomic
// slot-question swap.
//
// Body: { "questionId": "uuid" | null }
//   - questionId provided → unlink any existing question on this slot,
//     then link the new question. Both must belong to the same exam.
//   - questionId null → just clear the link.
func (a *App) handleAssignQuestionToSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")
	examID, _, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked", r)
		return
	}

	var req struct {
		QuestionID *string `json:"questionId"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}

	if err := blueprintsmodule.AssignQuestionToSlotTransaction(r.Context(), a.db, examID, slotID, req.QuestionID); err != nil {
		switch {
		case errors.Is(err, blueprintsmodule.ErrQuestionNotFound):
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		case errors.Is(err, blueprintsmodule.ErrQuestionDifferentExam):
			writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Question belongs to a different exam", r)
		default:
			writeErrorJSON(w, http.StatusInternalServerError, "assign_failed", "Could not assign question to slot", r)
		}
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_assigned", "exam_blueprint_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{
		"slotId":     slotID,
		"questionId": req.QuestionID,
		"status":     "assigned",
	})
}

// resolveExamSlotParent returns (examID, blueprintID, blueprintStatus,
// tenantID, ok) for an exam_blueprint_slot lookup. Writes the response
// and returns ok=false on error.
func (a *App) resolveExamSlotParent(
	w http.ResponseWriter, r *http.Request, slotID string,
) (examID, blueprintID, blueprintStatus, tenantID string, ok bool) {
	parent, err := blueprintsmodule.ResolveExamSlotParent(r.Context(), a.db, slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return "", "", "", "", false
	}
	return parent.ExamID, parent.BlueprintID, parent.BlueprintStatus, parent.TenantID, true
}

func (a *App) registerBlueprintSlotAIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/exam-blueprint-slots/{slotId}/ai-edit", a.handleAIEditExamBlueprintSlot)
}

func (a *App) handleAIEditExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	slotID := r.PathValue("slotId")
	examID, _, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state", "Blueprint is locked", r)
		return
	}
	var req struct {
		Instruction string `json:"instruction"`
	}
	if err := readJSON(r, &req); err != nil || orchestrator.TrimmedValue(req.Instruction) == "" {
		writeValidationError(w, orchestrator.MissingInstructionFields(), r)
		return
	}
	beforePayload, err := blueprintsmodule.LoadSlotPayload(r.Context(), a.db, "exam_blueprint_slots", slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	before := fromDomainSlotPayload(beforePayload)
	after, handled := a.buildDeterministicBlueprintSlotRepair(r.Context(), tenantID, examID, req.Instruction, before)
	if !handled {
		after, err = a.generateBlueprintSlotEditDraft(r.Context(), tenantID, auth.UserID, slotID, req.Instruction, before)
	}
	if err != nil {
		a.logger.Error("AI blueprint slot edit failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_error", "AI belum bisa membuat perubahan slot. Coba instruksi yang lebih spesifik.", r)
		return
	}
	merged := fromDomainSlotPayload(blueprintdomain.MergeSlotPayload(toDomainSlotPayload(before), toDomainSlotPayload(after)))
	merged = a.repairBlueprintSlotEditPayload(r.Context(), tenantID, examID, merged)
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(merged)); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	diff := orchestrator.BuildSlotEditDiff(slotPayloadComparableInputFromApp(before), slotPayloadComparableInputFromApp(merged))
	if len(diff) == 0 {
		writeValidationError(w, orchestrator.NoMeaningfulSlotChangeFields(), r)
		return
	}
	warnings := blueprintsmodule.BlueprintSlotEditWarnings(r.Context(), a.db, slotID)
	args := agentEditBlueprintSlotArgs{SlotID: slotID, Instruction: req.Instruction, Before: before, After: merged}
	raw := orchestrator.MustJSONBytes(args)
	preview := blueprint.RenderSlotEditPreview(orchestrator.BlueprintDiffsFromSlotEditDiff(diff), warnings)
	proposalID, err := a.createAgentProposal(r, tenantID, auth.UserID, "", orchestrator.WorkflowEditBlueprintSlot, raw, preview)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "proposal_failed", "Could not create proposal", r)
		return
	}
	writeJSON(w, http.StatusOK, blueprintSlotAIEditResponse{ProposalID: proposalID, Workflow: orchestrator.WorkflowEditBlueprintSlot, Before: before, After: merged, Diff: diff, Warnings: warnings, Preview: preview})
}

func (a *App) buildDeterministicBlueprintSlotRepair(ctx context.Context, tenantID, examID, instruction string, before slotPayload) (slotPayload, bool) {
	if !orchestrator.ShouldDeterministicCPRepair(instruction, before.CapaianPembelajaran, before.ElemenCP) {
		return slotPayload{}, false
	}
	ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
	if err != nil {
		return slotPayload{}, false
	}
	after, ok := blueprint.BuildDeterministicCPRepair(instruction, toDomainSlotPayload(before), orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(ctxResp)))
	return fromDomainSlotPayload(after), ok
}

func (a *App) repairBlueprintSlotEditPayload(ctx context.Context, tenantID, examID string, payload slotPayload) slotPayload {
	if !orchestrator.HasTextPtr(payload.ElemenCP) {
		return payload
	}
	ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
	if err != nil {
		return payload
	}
	return fromDomainSlotPayload(blueprint.RepairSlotEditPayload(toDomainSlotPayload(payload), orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(ctxResp)).Elements))
}

func (a *App) generateBlueprintSlotEditDraft(ctx context.Context, tenantID, userID, slotID, instruction string, before slotPayload) (slotPayload, error) {
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return slotPayload{}, err
	}
	result, err := blueprint.GenerateSlotEditDraft(ctx, blueprint.GenerateSlotEditDraftInput{SlotID: slotID, Instruction: instruction, Before: toDomainSlotPayload(before)}, func(ctx context.Context, prompt, userMessage string) (string, error) {
		return a.callBlueprintSlotEditLLMJSON(ctx, provider, prompt, userMessage)
	})
	if err != nil {
		if result.ParseError != nil {
			a.logger.Error("blueprint slot edit parse failed", "content", result.Content, "error", result.ParseError, "repairError", result.RepairError)
		}
		return slotPayload{}, err
	}
	return fromDomainSlotPayload(result.Payload), nil
}

func (a *App) callBlueprintSlotEditLLMJSON(ctx context.Context, provider ai.Provider, prompt, userMessage string) (string, error) {
	resp, err := a.callLLMWithProviderOptions(ctx, provider, []ai.Message{{Role: "system", Content: prompt}, {Role: "user", Content: userMessage}}, 0.2, 6000, blueprint.SlotEditResponseFormatOption())
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", blueprint.EmptySlotEditResponseError()
	}
	content := blueprint.ExtractSlotEditJSONContent(resp.Choices[0].Message.Content)
	if content == "" {
		return "", blueprint.EmptySlotEditContentError()
	}
	return content, nil
}

// Blueprint Templates — reusable kisi-kisi structures per ADR-0010.
//
// Templates live in a tenant-wide library and are cloned (snapshot)
// into individual exams via clone_blueprint_to_exam. Templates support
// the full ownership + collaborator model from ADR-0009.
//
// Lifecycle:
//   draft     — under construction
//   published — frozen for use; can still be cloned but not edited
//                without bumping `version` (advisory)
//   archived  — hidden from new selections but retained for audit and
//                so already-cloned exam blueprints keep their lineage

func (a *App) registerBlueprintTemplateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/blueprint-templates", a.handleListBlueprintTemplates)
	mux.HandleFunc("POST /api/v1/blueprint-templates", a.handleCreateBlueprintTemplate)
	mux.HandleFunc("GET /api/v1/blueprint-templates/{id}", a.handleGetBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}", a.handleUpdateBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/publish", a.handlePublishBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/unpublish", a.handleUnpublishBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/archive", a.handleArchiveBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/restore", a.handleRestoreBlueprintTemplate)
	mux.HandleFunc("DELETE /api/v1/blueprint-templates/{id}", a.handleHardDeleteBlueprintTemplate)
}

// handleCloneBlueprintToExam implements:
//
//	POST /api/v1/exams/{id}/blueprint/clone
//	Body: { "templateId": "uuid", "replace": false }
func (a *App) handleCloneBlueprintToExam(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var req struct {
		TemplateID string `json:"templateId"`
		Replace    bool   `json:"replace"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if req.TemplateID == "" {
		writeValidationError(w, map[string]string{"templateId": "templateId is required"}, r)
		return
	}
	if !a.requireBlueprintAccess(w, r, req.TemplateID, ActionRead) {
		return
	}

	auth := AuthFromContext(r.Context())
	result, err := blueprintsmodule.CloneTemplateToExam(r.Context(), a.db, blueprintsmodule.CloneBlueprintInput{TenantID: tenantID, ExamID: examID, TemplateID: req.TemplateID, Replace: req.Replace, UserID: auth.UserID})
	if err != nil {
		switch blueprintsmodule.ClassifyCloneBlueprintError(err) {
		case blueprintsmodule.CloneBlueprintErrorExamNotFound:
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Exam not found", r)
		case blueprintsmodule.CloneBlueprintErrorExamNotDraft:
			writeErrorJSON(w, http.StatusConflict, "invalid_state", "Cannot apply blueprint to a non-draft exam", r)
		case blueprintsmodule.CloneBlueprintErrorBlueprintExists:
			writeErrorJSON(w, http.StatusConflict, "blueprint_exists", "Exam already has a blueprint. Pass replace=true to overwrite.", r)
		case blueprintsmodule.CloneBlueprintErrorTemplateNotFound:
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Template not found", r)
		default:
			a.logger.Error("clone blueprint failed", "error", err)
			writeErrorJSON(w, http.StatusInternalServerError, "clone_failed", "Could not apply blueprint", r)
		}
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.cloned", "exam_blueprint", result.BlueprintID, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": result.BlueprintID, "status": "cloned", "examId": examID, "templateId": req.TemplateID, "replaced": result.Replaced})
}

func (a *App) handleExportExamBlueprintToTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	var req struct {
		Title        string `json:"title"`
		Description  string `json:"description"`
		SubjectCode  string `json:"subjectCode"`
		GradeOrPhase string `json:"gradeOrPhase"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		writeValidationError(w, map[string]string{"title": "title is required"}, r)
		return
	}

	auth := AuthFromContext(r.Context())
	newTemplateID, err := blueprintsmodule.ExportExamBlueprintToTemplate(r.Context(), a.db, blueprintsmodule.ExportExamBlueprintToTemplateInput{TenantID: tenantID, ExamID: examID, OwnerUserID: auth.UserID, Title: req.Title, Description: req.Description, SubjectCode: req.SubjectCode, GradeOrPhase: req.GradeOrPhase})
	if err != nil {
		if blueprintsmodule.IsNoBlueprintExportError(err) {
			writeErrorJSON(w, http.StatusConflict, "no_blueprint", "Exam does not have a blueprint to export. Apply or build one first.", r)
			return
		}
		a.logger.Error("export blueprint template failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "export_failed", "Could not export blueprint template", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "blueprint_templates.exported_from_exam", "blueprint_template", newTemplateID, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": newTemplateID, "status": "draft"})
}

func (a *App) handleListBlueprintTemplates(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")
	curriculum := httpx.QueryString(r, "curriculum", "merdeka")
	bptype := httpx.QueryString(r, "type", "")

	filter := blueprintsmodule.TemplateListFilter{Search: search, Status: status, Curriculum: curriculum, Type: bptype, Limit: p.PageSize, Offset: p.Offset}
	total, err := blueprintsmodule.CountBlueprintTemplates(r.Context(), a.db, tenantID, filter)
	if err != nil {
		a.logger.Error("count blueprint templates failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load blueprint templates", r)
		return
	}
	out, err := blueprintsmodule.ListBlueprintTemplates(r.Context(), a.db, tenantID, filter)
	if err != nil {
		a.logger.Error("list blueprint templates failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load blueprint templates", r)
		return
	}
	ids := make([]string, 0, len(out))
	for _, t := range out {
		ids = append(ids, t.ID)
	}

	// Compute canAccess in batch (per ADR-0009 list-response contract)
	auth := AuthFromContext(r.Context())
	access := a.canAccessBlueprintReadBatch(r.Context(), tenantID, auth, ids)
	for i := range out {
		out[i].CanAccess = access[out[i].ID]
	}

	writeJSON(w, http.StatusOK, httpx.NewPaginatedResponse(out, p, total))
}

// canAccessBlueprintReadBatch is the equivalent of the exam/course
// helpers, scoped to blueprint_templates. No subject fallback.
func (a *App) canAccessBlueprintReadBatch(
	ctx context.Context, tenantID string, auth *AuthContext, templateIDs []string,
) map[string]bool {
	out := make(map[string]bool, len(templateIDs))
	if len(templateIDs) == 0 || auth == nil || auth.UserID == "" {
		return out
	}
	if isTenantAdmin(auth) {
		for _, id := range templateIDs {
			out[id] = true
		}
		return out
	}
	access, err := blueprintsmodule.AccessibleTemplateIDs(ctx, a.db, tenantID, auth.UserID, templateIDs)
	if err != nil {
		a.logger.Error("canAccessBlueprintReadBatch query failed", "error", err)
		return out
	}
	return access
}

func (a *App) handleGetBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	id := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, id, ActionRead) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	t, err := blueprintsmodule.LoadBlueprintTemplate(r.Context(), a.db, tenantID, id)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Blueprint template not found", r)
		return
	}
	t.CanAccess = true // already verified by requireBlueprintAccess
	writeJSON(w, http.StatusOK, t)
}

func (a *App) handleCreateBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var req struct {
		Title          string `json:"title"`
		Description    string `json:"description"`
		CurriculumCode string `json:"curriculumCode"` // Merdeka-only in current product flow.
		SubjectCode    string `json:"subjectCode"`
		GradeOrPhase   string `json:"gradeOrPhase"`
		BlueprintType  string `json:"blueprintType"` // kept as reguler for Merdeka kisi-kisi
		StrictCoverage *bool  `json:"strictCoverage"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.CurriculumCode = "merdeka"
	req.BlueprintType = "reguler"

	fields := map[string]string{}
	if req.Title == "" {
		fields["title"] = "Title is required"
	}
	for key, message := range tenancymodule.ValidateTenantPhaseValue(r.Context(), func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, "gradeOrPhase", req.GradeOrPhase) {
		fields[key] = message
	}
	// Blueprints are now finalized around Kurikulum Merdeka only.
	// Older K13/AKM rows remain readable in the database for compatibility,
	// but new templates always use merdeka + reguler.
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}

	strict := false
	if req.StrictCoverage != nil {
		strict = *req.StrictCoverage
	}

	auth := AuthFromContext(r.Context())
	id, err := blueprintsmodule.CreateBlueprintTemplate(r.Context(), a.db, blueprintsmodule.CreateTemplateInput{TenantID: tenantID, OwnerUserID: auth.UserID, Title: req.Title, Description: req.Description, CurriculumCode: req.CurriculumCode, SubjectCode: req.SubjectCode, GradeOrPhase: req.GradeOrPhase, BlueprintType: req.BlueprintType, StrictCoverage: strict})
	if err != nil {
		a.logger.Error("create blueprint template failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed",
			"Could not create blueprint template", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.create", "blueprint_template", id, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "status": "draft"})
}

func (a *App) handleUpdateBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	id := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, id, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var req struct {
		Title          *string `json:"title"`
		Description    *string `json:"description"`
		SubjectCode    *string `json:"subjectCode"`
		GradeOrPhase   *string `json:"gradeOrPhase"`
		StrictCoverage *bool   `json:"strictCoverage"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if req.GradeOrPhase != nil {
		if fields := tenancymodule.ValidateTenantPhaseValue(r.Context(), func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
			return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
		}, tenantID, "gradeOrPhase", *req.GradeOrPhase); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return
		}
	}
	updated, err := blueprintsmodule.UpdateBlueprintTemplate(r.Context(), a.db, blueprintsmodule.UpdateTemplateInput{TemplateID: id, TenantID: tenantID, Title: req.Title, Description: req.Description, SubjectCode: req.SubjectCode, GradeOrPhase: req.GradeOrPhase, StrictCoverage: req.StrictCoverage})
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update blueprint template", r)
		return
	}
	if !updated {
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "no_change"})
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.update", "blueprint_template", id, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "updated"})
}

func (a *App) handlePublishBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "published",
		"draft", "Template is not in draft status", "publish")
}

// handleUnpublishBlueprintTemplate returns a published template back
// to draft so its slots / metadata can be edited again. Per user
// feedback (Phase 9.10): once published, downstream changes are
// disallowed by the standards UI; teachers still need to fix typos
// or refine indikator. Reverting to draft is allowed only when the
// template is currently published — archived templates must be
// restored first. Existing exam_blueprints already cloned from this
// template are unaffected (they are independent snapshots).
func (a *App) handleUnpublishBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "draft",
		"published", "Template is not in published status", "unpublish")
}

func (a *App) handleArchiveBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "archived",
		"", "", "archive")
}

func (a *App) handleRestoreBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "draft",
		"archived", "Template is not archived", "restore")
}

func (a *App) handleHardDeleteBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	id := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, id, ActionDelete) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	deleted, err := blueprintsmodule.DeleteBlueprintTemplate(r.Context(), a.db, tenantID, id)
	if err != nil {
		a.logger.Error("hard delete blueprint template failed", "error", err, "templateId", id)
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed", "Could not permanently delete blueprint", r)
		return
	}
	if !deleted {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Template not found", r)
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.hard_delete", "blueprint_template", id, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "deleted"})
}

// transitionBlueprintTemplate is a small DRY helper for status-change
// endpoints. When `requiredFrom` is empty, any current status is accepted.
func (a *App) transitionBlueprintTemplate(
	w http.ResponseWriter, r *http.Request,
	to, requiredFrom, conflictMsg, action string,
) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	id := r.PathValue("id")
	// archive/publish are delete-class; restore is write-class. Use
	// ActionDelete for archive/publish so only owner+admin can do it,
	// matching the exam pattern.
	wantedAction := ActionDelete
	if action == "restore" {
		wantedAction = ActionWrite
	}
	if !a.requireBlueprintAccess(w, r, id, wantedAction) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	updated, err := blueprintsmodule.TransitionBlueprintTemplate(r.Context(), a.db, tenantID, id, to, requiredFrom)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, action+"_failed",
			"Could not "+action+" template", r)
		return
	}
	if !updated {
		if conflictMsg != "" {
			writeErrorJSON(w, http.StatusConflict, "invalid_state", conflictMsg, r)
		} else {
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Template not found", r)
		}
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates."+action, "blueprint_template", id, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": to})
}
