package people

import (
	"net/http"
	"strconv"
	"strings"

	"morfoschools/backend/internal/platform/httpx"
)

func (h *Handler) RegisterTeacherRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/teachers", h.handleListTeachers)
	mux.HandleFunc("POST /api/v1/teachers", h.handleCreateTeacher)
	mux.HandleFunc("PATCH /api/v1/teachers/{id}", h.handleUpdateTeacher)
	mux.HandleFunc("PATCH /api/v1/teachers/{id}/archive", h.handleArchiveTeacher)
	mux.HandleFunc("PATCH /api/v1/teachers/{id}/restore", h.handleRestoreTeacher)
}

func (h *Handler) handleListTeachers(w http.ResponseWriter, r *http.Request) {
	// users:read covers the admin roster; teachers:read is the narrower grant
	// for teachers who need to pick a colleague (e.g. exam proctor
	// assignment) but get no CRUD on teacher accounts — mirrors students:read.
	if !h.deps.RequireAnyPermission(w, r, "users:read", "teachers:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")

	countQuery := `SELECT COUNT(*) FROM teachers t JOIN users u ON u.id = t.user_id WHERE t.tenant_id = $1`
	countArgs := []any{tenantID}
	argIdx := 2

	if search != "" {
		countQuery += ` AND (u.display_name ILIKE $` + strconv.Itoa(argIdx) + ` OR u.email ILIKE $` + strconv.Itoa(argIdx) + `)`
		countArgs = append(countArgs, "%"+search+"%")
		argIdx++
	}
	if status != "" {
		countQuery += ` AND t.status = $` + strconv.Itoa(argIdx)
		countArgs = append(countArgs, status)
		argIdx++
	}

	var total int
	if err := h.deps.DB.QueryRowContext(r.Context(), countQuery, countArgs...).Scan(&total); err != nil {
		h.deps.Logger.Error("count teachers failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "teachers_lookup_failed", "Could not load teachers", r)
		return
	}

	query := `SELECT t.id, t.user_id, u.email, u.display_name, t.employee_id, t.specialization, t.status, t.created_at
		FROM teachers t JOIN users u ON u.id = t.user_id
		WHERE t.tenant_id = $1`
	args := []any{tenantID}
	argIdx = 2

	if search != "" {
		query += ` AND (u.display_name ILIKE $` + strconv.Itoa(argIdx) + ` OR u.email ILIKE $` + strconv.Itoa(argIdx) + `)`
		args = append(args, "%"+search+"%")
		argIdx++
	}
	if status != "" {
		query += ` AND t.status = $` + strconv.Itoa(argIdx)
		args = append(args, status)
		argIdx++
	}

	query += ` ORDER BY t.created_at DESC LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, p.PageSize, p.Offset)

	rows, err := h.deps.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		h.deps.Logger.Error("list teachers failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "teachers_lookup_failed", "Could not load teachers", r)
		return
	}
	defer rows.Close()

	type TeacherRow struct {
		ID             string  `json:"id"`
		UserID         string  `json:"userId"`
		Email          string  `json:"email"`
		DisplayName    string  `json:"displayName"`
		EmployeeID     *string `json:"employeeId"`
		Specialization *string `json:"specialization"`
		Status         string  `json:"status"`
		CreatedAt      string  `json:"createdAt"`
	}

	var teachers []TeacherRow
	for rows.Next() {
		var t TeacherRow
		if err := rows.Scan(&t.ID, &t.UserID, &t.Email, &t.DisplayName, &t.EmployeeID, &t.Specialization, &t.Status, &t.CreatedAt); err != nil {
			h.deps.Logger.Error("scan teacher failed", "error", err)
			continue
		}
		teachers = append(teachers, t)
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(teachers, p, total))
}

func (h *Handler) handleCreateTeacher(w http.ResponseWriter, r *http.Request) {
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
		UserID         string `json:"userId"`
		EmployeeID     string `json:"employeeId"`
		Specialization string `json:"specialization"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	fields := map[string]string{}
	if strings.TrimSpace(req.UserID) == "" {
		fields["userId"] = "User ID is required"
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}

	// Verify user belongs to tenant
	var userExists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM tenant_memberships WHERE tenant_id = $1 AND user_id = $2)`,
		tenantID, req.UserID,
	).Scan(&userExists)
	if !userExists {
		h.deps.WriteValidation(w, map[string]string{"userId": "User not found in this tenant"}, r)
		return
	}

	// Check not already a teacher
	var alreadyExists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM teachers WHERE tenant_id = $1 AND user_id = $2)`,
		tenantID, req.UserID,
	).Scan(&alreadyExists)
	if alreadyExists {
		h.deps.WriteValidation(w, map[string]string{"userId": "User is already registered as a teacher"}, r)
		return
	}

	var teacherID string
	err := h.deps.DB.QueryRowContext(r.Context(),
		`INSERT INTO teachers (tenant_id, user_id, employee_id, specialization, status)
		 VALUES ($1, $2, NULLIF($3,''), NULLIF($4,''), 'active') RETURNING id`,
		tenantID, req.UserID, strings.TrimSpace(req.EmployeeID), strings.TrimSpace(req.Specialization),
	).Scan(&teacherID)
	if err != nil {
		h.deps.Logger.Error("insert teacher failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create teacher", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "teachers.create", "teacher", teacherID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{
		"id":     teacherID,
		"userId": req.UserID,
		"status": "active",
	})
}

func (h *Handler) handleUpdateTeacher(w http.ResponseWriter, r *http.Request) {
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

	teacherID := r.PathValue("id")
	if teacherID == "" {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Teacher ID is required", r)
		return
	}

	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM teachers WHERE id = $1 AND tenant_id = $2)`,
		teacherID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Teacher not found", r)
		return
	}

	var req struct {
		EmployeeID     *string `json:"employeeId"`
		Specialization *string `json:"specialization"`
		Status         *string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if req.EmployeeID != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE teachers SET employee_id = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.EmployeeID), teacherID)
	}
	if req.Specialization != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE teachers SET specialization = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.Specialization), teacherID)
	}
	if req.Status != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE teachers SET status = $1, updated_at = now() WHERE id = $2`, *req.Status, teacherID)
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "teachers.update", "teacher", teacherID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": teacherID, "status": "updated"})
}

func (h *Handler) handleArchiveTeacher(w http.ResponseWriter, r *http.Request) {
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

	teacherID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM teachers WHERE id = $1 AND tenant_id = $2)`,
		teacherID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Teacher not found", r)
		return
	}

	userID, _ := h.deps.UserIDForProfile(r.Context(), h.deps.DB, "teachers", teacherID)

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.Logger.Error("begin tx failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive teacher", r)
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(),
		`UPDATE teachers SET status = 'archived', updated_at = now() WHERE id = $1`, teacherID,
	); err != nil {
		h.deps.Logger.Error("archive teacher failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive teacher", r)
		return
	}

	cascaded, err := h.deps.CascadeArchiveUserIfOrphan(r.Context(), tx, userID)
	if err != nil {
		h.deps.Logger.Error("cascade archive user failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive teacher", r)
		return
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive teacher", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "teachers.archive", "teacher", teacherID)
	if cascaded {
		h.deps.Audit(r, &tenantID, auth.UserID, "users.archive_cascade", "user", userID)
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{
		"status":       "archived",
		"userArchived": cascaded,
	})
}

func (h *Handler) handleRestoreTeacher(w http.ResponseWriter, r *http.Request) {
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

	teacherID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM teachers WHERE id = $1 AND tenant_id = $2)`,
		teacherID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Teacher not found", r)
		return
	}

	userID, _ := h.deps.UserIDForProfile(r.Context(), h.deps.DB, "teachers", teacherID)

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore teacher", r)
		return
	}
	defer tx.Rollback()

	if err := h.deps.RestoreProfile(r.Context(), tx, "teachers", teacherID, "active"); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore teacher", r)
		return
	}
	resolved, taken, err := h.deps.RestoreUser(r.Context(), tx, userID, "")
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore teacher", r)
		return
	}
	if taken {
		h.deps.WriteValidation(w, map[string]string{
			"email": "Email " + resolved + " is already in use. Restore the user account manually with a new email first.",
		}, r)
		return
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore teacher", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "teachers.restore", "teacher", teacherID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": teacherID, "status": "active"})
}
