package app

import (
	identitymodule "morfoschools/backend/internal/modules/identity"
	"morfoschools/backend/internal/platform/httpx"
	"net/http"
	"strings"
)

func (a *App) registerUserRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/users", a.handleListUsers)
	mux.HandleFunc("GET /api/v1/collaborator-candidates", a.handleSearchCollaboratorCandidates)
	mux.HandleFunc("POST /api/v1/users", a.handleCreateUser)
	mux.HandleFunc("PATCH /api/v1/users/{id}", a.handleUpdateUser)
	mux.HandleFunc("PATCH /api/v1/users/{id}/archive", a.handleArchiveUser)
	mux.HandleFunc("PATCH /api/v1/users/{id}/restore", a.handleRestoreUser)
}

// handleSearchCollaboratorCandidates is the narrow directory lookup behind
// the exam/course/blueprint "add collaborator" picker. Deliberately separate
// from handleListUsers: that endpoint accepts a role= filter and is the
// admin roster (Admin/Teachers/Students/Staff pages), gated to users:read
// only. A teacher has no reason to enumerate accounts by role, but does need
// to find a specific colleague by name to invite them onto their own exam —
// so this endpoint is gated by "you can write to something collaboration
// applies to" instead, ignores role filtering, and always requires a search
// term so it can't be used to dump the tenant's user list.
func (a *App) handleSearchCollaboratorCandidates(w http.ResponseWriter, r *http.Request) {
	if !a.RequireAnyPermission(w, r, "users:read", "exams:write", "courses:write", "blueprints:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	search := strings.TrimSpace(httpx.QueryString(r, "search", ""))
	if len(search) < 2 {
		writeJSON(w, http.StatusOK, httpx.NewPaginatedResponse([]identitymodule.UserRow{}, httpx.Pagination{Page: 1, PageSize: 10}, 0))
		return
	}
	users, total, err := identitymodule.ListUsers(r.Context(), a.db, tenantID, identitymodule.UserListFilter{
		Search: search, Status: "active", Limit: 10, Offset: 0,
	})
	if err != nil {
		a.logger.Error("search collaborator candidates failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "users_lookup_failed", "Could not search users", r)
		return
	}
	writeJSON(w, http.StatusOK, httpx.NewPaginatedResponse(users, httpx.Pagination{Page: 1, PageSize: 10}, total))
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
	hash, err := hashPassword(req.Password)
	if err != nil {
		a.logger.Error("hash password failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create user", r)
		return
	}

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
		hash, err := hashPassword(password)
		if err != nil {
			a.logger.Error("hash password failed", "error", err)
			writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update user", r)
			return
		}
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
