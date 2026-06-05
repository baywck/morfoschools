package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	identitymodule "morfoschools/backend/internal/modules/identity"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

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
	token, err := generateSessionToken()
	if err != nil {
		a.logger.Error("generate session token failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "login_failed", "Login failed", r)
		return
	}
	tokenHash := hashSessionToken(token)
	expiresAt := time.Now().Add(24 * time.Hour)

	err = identitymodule.CreateSession(r.Context(), a.db, userID, tokenHash, effectiveTenantID, ip, r.UserAgent(), expiresAt)
	if err != nil {
		a.logger.Error("create session failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "login_failed", "Login failed", r)
		return
	}

	// Generate CSRF token
	csrfToken, err := generateCSRFToken()
	if err != nil {
		a.logger.Error("generate csrf token failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "login_failed", "Login failed", r)
		return
	}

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
		if err != nil || csrfCookie.Value == "" {
			writeErrorJSON(w, http.StatusForbidden, "csrf_missing", "CSRF token cookie missing", r)
			return
		}
		if subtle.ConstantTimeCompare([]byte(csrfCookie.Value), []byte(csrfHeader)) != 1 {
			writeErrorJSON(w, http.StatusForbidden, "csrf_invalid", "CSRF token mismatch", r)
			return
		}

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

func generateSessionToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashSessionToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func generateCSRFToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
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

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=1,p=4$%s$%s",
		hex.EncodeToString(salt),
		hex.EncodeToString(hash),
	), nil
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
