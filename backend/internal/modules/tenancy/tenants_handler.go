package tenancy

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"morfoschools/backend/internal/platform/httpx"
)

func (h *Handler) RegisterTenantRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/tenants", h.handleListTenants)
	mux.HandleFunc("POST /api/v1/tenants", h.handleCreateTenant)
	mux.HandleFunc("PATCH /api/v1/tenants/{id}", h.handleUpdateTenant)
	mux.HandleFunc("POST /api/v1/tenants/{id}/logo", h.handleUploadTenantLogo)
	mux.HandleFunc("PATCH /api/v1/tenants/{id}/archive", h.handleArchiveTenant)
}

// --- List Tenants (platform admin only) ---

func (h *Handler) handleListTenants(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "tenants:read") {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")

	// Count
	countQuery := `SELECT COUNT(*) FROM tenants WHERE 1=1`
	countArgs := []any{}
	argIdx := 1

	if search != "" {
		countQuery += ` AND (name ILIKE $` + strconv.Itoa(argIdx) + ` OR code ILIKE $` + strconv.Itoa(argIdx) + `)`
		countArgs = append(countArgs, "%"+search+"%")
		argIdx++
	}
	if status != "" {
		countQuery += ` AND status = $` + strconv.Itoa(argIdx)
		countArgs = append(countArgs, status)
		argIdx++
	}

	var total int
	if err := h.deps.DB.QueryRowContext(r.Context(), countQuery, countArgs...).Scan(&total); err != nil {
		h.deps.Logger.Error("count tenants failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "tenants_lookup_failed", "Could not load tenants", r)
		return
	}

	// Query
	query := `SELECT id, name, code, status, logo_url, school_type, array_to_string(enabled_phases, ',') AS enabled_phases, include_vocational_subjects, created_at FROM tenants WHERE 1=1`
	args := []any{}
	argIdx = 1

	if search != "" {
		query += ` AND (name ILIKE $` + strconv.Itoa(argIdx) + ` OR code ILIKE $` + strconv.Itoa(argIdx) + `)`
		args = append(args, "%"+search+"%")
		argIdx++
	}
	if status != "" {
		query += ` AND status = $` + strconv.Itoa(argIdx)
		args = append(args, status)
		argIdx++
	}

	query += ` ORDER BY created_at DESC LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, p.PageSize, p.Offset)

	rows, err := h.deps.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		h.deps.Logger.Error("list tenants failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "tenants_lookup_failed", "Could not load tenants", r)
		return
	}
	defer rows.Close()

	type TenantRow struct {
		ID                        string   `json:"id"`
		Name                      string   `json:"name"`
		Code                      string   `json:"code"`
		Status                    string   `json:"status"`
		LogoURL                   *string  `json:"logoUrl"`
		SchoolType                string   `json:"schoolType"`
		EnabledPhases             []string `json:"enabledPhases"`
		IncludeVocationalSubjects bool     `json:"includeVocationalSubjects"`
		CreatedAt                 string   `json:"createdAt"`
	}

	var tenants []TenantRow
	for rows.Next() {
		var t TenantRow
		var enabledPhases string
		if err := rows.Scan(&t.ID, &t.Name, &t.Code, &t.Status, &t.LogoURL, &t.SchoolType, &enabledPhases, &t.IncludeVocationalSubjects, &t.CreatedAt); err != nil {
			h.deps.Logger.Error("scan tenant failed", "error", err)
			continue
		}
		t.EnabledPhases = parseDBTextArray(enabledPhases)
		tenants = append(tenants, t)
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(tenants, p, total))
}

// --- Create Tenant ---

func (h *Handler) handleCreateTenant(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "tenants:write") {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	var req struct {
		Name                      string   `json:"name"`
		Code                      string   `json:"code"`
		SchoolType                string   `json:"schoolType"`
		EnabledPhases             []string `json:"enabledPhases"`
		IncludeVocationalSubjects *bool    `json:"includeVocationalSubjects"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	// Validate
	fields := map[string]string{}
	req.Name = strings.TrimSpace(req.Name)
	req.Code = strings.TrimSpace(req.Code)
	if req.Name == "" {
		fields["name"] = "Name is required"
	}
	if req.Code == "" {
		fields["code"] = "Code is required"
	}
	if req.SchoolType == "" {
		req.SchoolType = "sma"
	}
	profile, errFields := normalizeTenantEducationProfile(req.SchoolType, req.EnabledPhases, req.IncludeVocationalSubjects)
	for k, v := range errFields {
		fields[k] = v
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}

	// Check code uniqueness
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM tenants WHERE code = $1)`, req.Code).Scan(&exists)
	if exists {
		h.deps.WriteValidation(w, map[string]string{"code": "Code already in use"}, r)
		return
	}

	// Insert
	auth := h.deps.AuthFromContext(r)
	var tenantID string
	err := h.deps.DB.QueryRowContext(r.Context(),
		`INSERT INTO tenants (name, code, status, school_type, enabled_phases, include_vocational_subjects) VALUES ($1, $2, 'active', $3, $4, $5) RETURNING id`,
		req.Name, req.Code, profile.SchoolType, profile.EnabledPhases, profile.IncludeVocationalSubjects,
	).Scan(&tenantID)
	if err != nil {
		h.deps.Logger.Error("insert tenant failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create tenant", r)
		return
	}

	// Create default theme
	_, _ = h.deps.DB.ExecContext(r.Context(),
		`INSERT INTO tenant_theme_settings (tenant_id, preset, primary_color, accent_color, brand_name)
		 VALUES ($1, 'default', 'oklch(0.55 0.15 250)', 'oklch(0.6 0.18 145)', $2)`,
		tenantID, req.Name,
	)

	// Seed default roles for the new tenant
	defaultRoles := []struct{ slug, name string }{
		{"master_admin", "Master Admin"},
		{"school_admin", "School Admin"},
		{"academic_admin", "Academic Admin"},
		{"teacher", "Teacher"},
		{"student", "Student"},
		{"staff", "Staff"},
		{"guardian", "Guardian"},
	}
	for _, role := range defaultRoles {
		_, _ = h.deps.DB.ExecContext(r.Context(),
			`INSERT INTO roles (tenant_id, slug, name) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
			tenantID, role.slug, role.name,
		)
	}

	// Audit
	h.deps.Audit(r, &tenantID, auth.UserID, "tenants.create", "tenant", tenantID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{
		"id":                        tenantID,
		"name":                      req.Name,
		"code":                      req.Code,
		"status":                    "active",
		"schoolType":                profile.SchoolType,
		"enabledPhases":             profile.EnabledPhases,
		"includeVocationalSubjects": profile.IncludeVocationalSubjects,
	})
}

// --- Update Tenant ---

func (h *Handler) handleUpdateTenant(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "tenants:write") {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	tenantID := r.PathValue("id")
	if tenantID == "" {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Tenant ID is required", r)
		return
	}
	if !h.deps.RequireTenantScope(w, r, tenantID) {
		return
	}

	// Verify tenant exists
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM tenants WHERE id = $1)`, tenantID).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Tenant not found", r)
		return
	}

	var req struct {
		Name                      *string  `json:"name"`
		Status                    *string  `json:"status"`
		SchoolType                *string  `json:"schoolType"`
		EnabledPhases             []string `json:"enabledPhases"`
		IncludeVocationalSubjects *bool    `json:"includeVocationalSubjects"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if req.Name != nil {
		_, err := h.deps.DB.ExecContext(r.Context(), `UPDATE tenants SET name = $1, updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.Name), tenantID)
		if err != nil {
			h.deps.Logger.Error("update tenant name failed", "error", err)
			h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update tenant", r)
			return
		}
	}
	if req.Status != nil {
		_, err := h.deps.DB.ExecContext(r.Context(), `UPDATE tenants SET status = $1, updated_at = now() WHERE id = $2`, *req.Status, tenantID)
		if err != nil {
			h.deps.Logger.Error("update tenant status failed", "error", err)
			h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update tenant", r)
			return
		}
	}
	if req.SchoolType != nil || req.EnabledPhases != nil || req.IncludeVocationalSubjects != nil {
		current, err := h.loadTenantEducationProfile(r.Context(), tenantID)
		if err != nil {
			h.deps.Logger.Error("load tenant education profile failed", "error", err)
			h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update tenant", r)
			return
		}
		schoolType := current.SchoolType
		if req.SchoolType != nil {
			schoolType = *req.SchoolType
		}
		phases := current.EnabledPhases
		if req.EnabledPhases != nil {
			phases = req.EnabledPhases
		}
		includeVocational := current.IncludeVocationalSubjects
		if req.IncludeVocationalSubjects != nil {
			includeVocational = *req.IncludeVocationalSubjects
		}
		profile, fields := normalizeTenantEducationProfile(schoolType, phases, &includeVocational)
		if len(fields) > 0 {
			h.deps.WriteValidation(w, fields, r)
			return
		}
		_, err = h.deps.DB.ExecContext(r.Context(), `UPDATE tenants SET school_type = $1, enabled_phases = $2, include_vocational_subjects = $3, updated_at = now() WHERE id = $4`, profile.SchoolType, profile.EnabledPhases, profile.IncludeVocationalSubjects, tenantID)
		if err != nil {
			h.deps.Logger.Error("update tenant education profile failed", "error", err)
			h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update tenant", r)
			return
		}
	}

	// Audit
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "tenants.update", "tenant", tenantID)

	// Return updated
	var name, code, status, schoolType string
	var enabledPhasesRaw string
	var includeVocational bool
	var logoURL *string
	_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT name, code, status, logo_url, school_type, array_to_string(enabled_phases, ','), include_vocational_subjects FROM tenants WHERE id = $1`, tenantID).Scan(&name, &code, &status, &logoURL, &schoolType, &enabledPhasesRaw, &includeVocational)
	enabledPhases := parseDBTextArray(enabledPhasesRaw)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{
		"id":                        tenantID,
		"name":                      name,
		"code":                      code,
		"status":                    status,
		"logoUrl":                   logoURL,
		"schoolType":                schoolType,
		"enabledPhases":             enabledPhases,
		"includeVocationalSubjects": includeVocational,
	})
}

func (h *Handler) handleUploadTenantLogo(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "tenants:write") {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	tenantID := r.PathValue("id")
	if tenantID == "" {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Tenant ID is required", r)
		return
	}
	if !h.deps.RequireTenantScope(w, r, tenantID) {
		return
	}
	var tenantName string
	err := h.deps.DB.QueryRowContext(r.Context(), `SELECT name FROM tenants WHERE id = $1`, tenantID).Scan(&tenantName)
	if err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Tenant not found", r)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	if err := r.ParseMultipartForm(2 << 20); err != nil {
		h.deps.WriteValidation(w, map[string]string{"logo": "Logo maksimal 2MB"}, r)
		return
	}
	file, header, err := r.FormFile("logo")
	if err != nil {
		h.deps.WriteValidation(w, map[string]string{"logo": "Logo file is required"}, r)
		return
	}
	defer file.Close()

	contentType := header.Header.Get("Content-Type")
	if !h.deps.AllowedLogoContentType(contentType) {
		h.deps.WriteValidation(w, map[string]string{"logo": "Logo harus berupa PNG, JPG, WEBP, GIF, atau SVG"}, r)
		return
	}
	key := h.deps.TenantLogoObjectKey(tenantName, header.Filename, contentType)
	logoURL, err := h.deps.UploadTenantLogo(r.Context(), key, contentType, file)
	if err != nil {
		h.deps.Logger.Error("upload tenant logo failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "upload_failed", "Could not upload logo", r)
		return
	}
	logoURL = logoURL + "?v=" + strconv.FormatInt(time.Now().UnixNano(), 10)
	_, err = h.deps.DB.ExecContext(r.Context(), `UPDATE tenants SET logo_url = $1, updated_at = now() WHERE id = $2`, logoURL, tenantID)
	if err != nil {
		h.deps.Logger.Error("save tenant logo failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not save logo", r)
		return
	}
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "tenants.logo_upload", "tenant", tenantID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": tenantID, "logoUrl": logoURL})
}

// --- Archive Tenant ---

func (h *Handler) handleArchiveTenant(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "tenants:write") {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	tenantID := r.PathValue("id")
	if tenantID == "" {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Tenant ID is required", r)
		return
	}
	if !h.deps.RequireTenantScope(w, r, tenantID) {
		return
	}

	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM tenants WHERE id = $1)`, tenantID).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Tenant not found", r)
		return
	}

	_, err := h.deps.DB.ExecContext(r.Context(), `UPDATE tenants SET status = 'archived', updated_at = now() WHERE id = $1`, tenantID)
	if err != nil {
		h.deps.Logger.Error("archive tenant failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive tenant", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "tenants.archive", "tenant", tenantID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "archived"})
}
