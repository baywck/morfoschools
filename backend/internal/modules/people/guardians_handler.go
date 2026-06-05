package people

import (
	"net/http"
	"strconv"
	"strings"

	"morfoschools/backend/internal/platform/httpx"
)

func (h *Handler) RegisterGuardianRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/guardians", h.handleListGuardians)
	mux.HandleFunc("POST /api/v1/guardians", h.handleCreateGuardian)
	mux.HandleFunc("PATCH /api/v1/guardians/{id}", h.handleUpdateGuardian)
	mux.HandleFunc("PATCH /api/v1/guardians/{id}/archive", h.handleArchiveGuardian)
	mux.HandleFunc("PATCH /api/v1/guardians/{id}/restore", h.handleRestoreGuardian)
	mux.HandleFunc("POST /api/v1/guardians/{id}/link-student", h.handleLinkStudentGuardian)
}

func (h *Handler) handleListGuardians(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "users:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")

	countQuery := `SELECT COUNT(*) FROM guardians WHERE tenant_id = $1`
	countArgs := []any{tenantID}
	argIdx := 2

	if search != "" {
		countQuery += ` AND (name ILIKE $` + strconv.Itoa(argIdx) + ` OR email ILIKE $` + strconv.Itoa(argIdx) + `)`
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
		h.deps.Logger.Error("count guardians failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "guardians_lookup_failed", "Could not load guardians", r)
		return
	}

	query := `SELECT id, user_id, name, phone, email, relationship, status, created_at FROM guardians WHERE tenant_id = $1`
	args := []any{tenantID}
	argIdx = 2

	if search != "" {
		query += ` AND (name ILIKE $` + strconv.Itoa(argIdx) + ` OR email ILIKE $` + strconv.Itoa(argIdx) + `)`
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
		h.deps.Logger.Error("list guardians failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "guardians_lookup_failed", "Could not load guardians", r)
		return
	}
	defer rows.Close()

	type GuardianRow struct {
		ID           string  `json:"id"`
		UserID       *string `json:"userId"`
		Name         string  `json:"name"`
		Phone        *string `json:"phone"`
		Email        *string `json:"email"`
		Relationship *string `json:"relationship"`
		Status       string  `json:"status"`
		CreatedAt    string  `json:"createdAt"`
	}

	var guardians []GuardianRow
	for rows.Next() {
		var g GuardianRow
		if err := rows.Scan(&g.ID, &g.UserID, &g.Name, &g.Phone, &g.Email, &g.Relationship, &g.Status, &g.CreatedAt); err != nil {
			h.deps.Logger.Error("scan guardian failed", "error", err)
			continue
		}
		guardians = append(guardians, g)
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(guardians, p, total))
}

func (h *Handler) handleCreateGuardian(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	var req struct {
		Name         string  `json:"name"`
		Phone        string  `json:"phone"`
		Email        string  `json:"email"`
		Relationship string  `json:"relationship"`
		Password     string  `json:"password"`
		UserID       *string `json:"userId"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	fields := map[string]string{}
	if strings.TrimSpace(req.Name) == "" {
		fields["name"] = "Name is required"
	}
	if strings.TrimSpace(req.Email) == "" {
		fields["email"] = "Email is required"
	}
	if req.UserID == nil && req.Password == "" {
		fields["password"] = "Password is required for new guardian"
	}
	if req.Password != "" && len(req.Password) < 6 {
		fields["password"] = "Password must be at least 6 characters"
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}

	// If no userId provided, create a user account for the guardian
	var userID *string
	if req.UserID != nil {
		userID = req.UserID
	} else if req.Password != "" {
		// Check email uniqueness
		var emailTaken bool
		_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)`, req.Email).Scan(&emailTaken)
		if emailTaken {
			h.deps.WriteValidation(w, map[string]string{"email": "Email already in use"}, r)
			return
		}

		hash, err := h.deps.HashPassword(req.Password)
		if err != nil {
			h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create guardian account", r)
			return
		}
		var newUserID string
		err = h.deps.DB.QueryRowContext(r.Context(),
			`INSERT INTO users (email, display_name, status) VALUES ($1, $2, 'active') RETURNING id`,
			req.Email, req.Name,
		).Scan(&newUserID)
		if err != nil {
			h.deps.Logger.Error("create guardian user failed", "error", err)
			h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create guardian account", r)
			return
		}
		_, _ = h.deps.DB.ExecContext(r.Context(), `INSERT INTO password_credentials (user_id, password_hash) VALUES ($1, $2)`, newUserID, hash)
		_, _ = h.deps.DB.ExecContext(r.Context(), `INSERT INTO tenant_memberships (tenant_id, user_id, status, is_primary) VALUES ($1, $2, 'active', true)`, tenantID, newUserID)
		_, _ = h.deps.DB.ExecContext(r.Context(),
			`INSERT INTO user_roles (tenant_id, user_id, role_id) SELECT $1, $2, id FROM roles WHERE tenant_id = $1 AND slug = 'guardian' ON CONFLICT DO NOTHING`,
			tenantID, newUserID,
		)
		userID = &newUserID
	}

	var guardianID string
	err := h.deps.DB.QueryRowContext(r.Context(),
		`INSERT INTO guardians (tenant_id, user_id, name, phone, email, relationship, status)
		 VALUES ($1, $2, $3, NULLIF($4,''), NULLIF($5,''), NULLIF($6,''), 'active') RETURNING id`,
		tenantID, userID, strings.TrimSpace(req.Name), strings.TrimSpace(req.Phone), strings.TrimSpace(req.Email), strings.TrimSpace(req.Relationship),
	).Scan(&guardianID)
	if err != nil {
		h.deps.Logger.Error("insert guardian failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create guardian", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "guardians.create", "guardian", guardianID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": guardianID, "name": req.Name, "status": "active"})
}

func (h *Handler) handleUpdateGuardian(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	guardianID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM guardians WHERE id = $1 AND tenant_id = $2)`,
		guardianID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Guardian not found", r)
		return
	}

	var req struct {
		Name         *string `json:"name"`
		Phone        *string `json:"phone"`
		Email        *string `json:"email"`
		Relationship *string `json:"relationship"`
		Status       *string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if req.Name != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE guardians SET name = $1, updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.Name), guardianID)
	}
	if req.Phone != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE guardians SET phone = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.Phone), guardianID)
	}
	if req.Email != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE guardians SET email = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.Email), guardianID)
	}
	if req.Relationship != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE guardians SET relationship = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.Relationship), guardianID)
	}
	if req.Status != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE guardians SET status = $1, updated_at = now() WHERE id = $2`, *req.Status, guardianID)
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "guardians.update", "guardian", guardianID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": guardianID, "status": "updated"})
}

func (h *Handler) handleArchiveGuardian(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	guardianID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM guardians WHERE id = $1 AND tenant_id = $2)`,
		guardianID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Guardian not found", r)
		return
	}

	// Guardians may exist without a user account (free-form contact rows).
	// userIDForProfile returns "" in that case and cascade is skipped.
	userID, _ := h.deps.UserIDForProfile(r.Context(), h.deps.DB, "guardians", guardianID)

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive guardian", r)
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(),
		`UPDATE guardians SET status = 'archived', updated_at = now() WHERE id = $1`, guardianID,
	); err != nil {
		h.deps.Logger.Error("archive guardian failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive guardian", r)
		return
	}

	cascaded, err := h.deps.CascadeArchiveUserIfOrphan(r.Context(), tx, userID)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive guardian", r)
		return
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive guardian", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "guardians.archive", "guardian", guardianID)
	if cascaded {
		h.deps.Audit(r, &tenantID, auth.UserID, "users.archive_cascade", "user", userID)
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{
		"status":       "archived",
		"userArchived": cascaded,
	})
}

func (h *Handler) handleRestoreGuardian(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	guardianID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM guardians WHERE id = $1 AND tenant_id = $2)`,
		guardianID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Guardian not found", r)
		return
	}

	userID, _ := h.deps.UserIDForProfile(r.Context(), h.deps.DB, "guardians", guardianID)

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore guardian", r)
		return
	}
	defer tx.Rollback()

	if err := h.deps.RestoreProfile(r.Context(), tx, "guardians", guardianID, "active"); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore guardian", r)
		return
	}
	if userID != "" {
		resolved, taken, err := h.deps.RestoreUser(r.Context(), tx, userID, "")
		if err != nil {
			h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore guardian", r)
			return
		}
		if taken {
			h.deps.WriteValidation(w, map[string]string{
				"email": "Email " + resolved + " is already in use. Restore the user account manually with a new email first.",
			}, r)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore guardian", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "guardians.restore", "guardian", guardianID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": guardianID, "status": "active"})
}

// --- Link Student-Guardian ---

func (h *Handler) handleLinkStudentGuardian(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	guardianID := r.PathValue("id")
	var guardianExists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM guardians WHERE id = $1 AND tenant_id = $2)`,
		guardianID, tenantID,
	).Scan(&guardianExists)
	if !guardianExists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Guardian not found", r)
		return
	}

	var req struct {
		StudentID string `json:"studentId"`
		IsPrimary bool   `json:"isPrimary"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	fields := map[string]string{}
	if strings.TrimSpace(req.StudentID) == "" {
		fields["studentId"] = "Student ID is required"
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}

	// Verify student belongs to tenant
	var studentExists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM students WHERE id = $1 AND tenant_id = $2)`,
		req.StudentID, tenantID,
	).Scan(&studentExists)
	if !studentExists {
		h.deps.WriteValidation(w, map[string]string{"studentId": "Student not found in this tenant"}, r)
		return
	}

	// If setting as primary, unset existing primary
	if req.IsPrimary {
		_, _ = h.deps.DB.ExecContext(r.Context(),
			`UPDATE student_guardians SET is_primary = false WHERE tenant_id = $1 AND student_id = $2 AND is_primary = true`,
			tenantID, req.StudentID,
		)
	}

	var linkID string
	err := h.deps.DB.QueryRowContext(r.Context(),
		`INSERT INTO student_guardians (tenant_id, student_id, guardian_id, is_primary)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (tenant_id, student_id, guardian_id) DO UPDATE SET is_primary = EXCLUDED.is_primary
		 RETURNING id`,
		tenantID, req.StudentID, guardianID, req.IsPrimary,
	).Scan(&linkID)
	if err != nil {
		h.deps.Logger.Error("link student-guardian failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "link_failed", "Could not link student and guardian", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "guardians.link_student", "student_guardian", linkID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": linkID, "studentId": req.StudentID, "guardianId": guardianID, "isPrimary": req.IsPrimary})
}
