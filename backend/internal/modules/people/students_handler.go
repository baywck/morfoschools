package people

import (
	"net/http"
	"strconv"
	"strings"

	"morfoschools/backend/internal/platform/httpx"
)

func (h *Handler) RegisterStudentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/students", h.handleListStudents)
	mux.HandleFunc("POST /api/v1/students", h.handleCreateStudent)
	mux.HandleFunc("PATCH /api/v1/students/{id}", h.handleUpdateStudent)
	mux.HandleFunc("PATCH /api/v1/students/{id}/archive", h.handleArchiveStudent)
	mux.HandleFunc("PATCH /api/v1/students/{id}/restore", h.handleRestoreStudent)
}

func (h *Handler) handleListStudents(w http.ResponseWriter, r *http.Request) {
	// users:read covers admin roles managing every account type; students:read
	// is the narrower grant for teachers who need their roster but nothing
	// else user-management-shaped (Admin, Teachers, Staff stay users:read-only).
	if !h.deps.RequireAnyPermission(w, r, "users:read", "students:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")
	classFilter := httpx.QueryString(r, "classSectionId", "")

	countQuery := `SELECT COUNT(*) FROM students s JOIN users u ON u.id = s.user_id WHERE s.tenant_id = $1 AND s.status != 'archived'`
	countArgs := []any{tenantID}
	argIdx := 2

	if classFilter != "" {
		countQuery += ` AND s.class_section_id = $` + strconv.Itoa(argIdx)
		countArgs = append(countArgs, classFilter)
		argIdx++
	}
	if search != "" {
		countQuery += ` AND (u.display_name ILIKE $` + strconv.Itoa(argIdx) + ` OR u.email ILIKE $` + strconv.Itoa(argIdx) + `)`
		countArgs = append(countArgs, "%"+search+"%")
		argIdx++
	}
	if status != "" {
		countQuery += ` AND s.status = $` + strconv.Itoa(argIdx)
		countArgs = append(countArgs, status)
		argIdx++
	}

	var total int
	if err := h.deps.DB.QueryRowContext(r.Context(), countQuery, countArgs...).Scan(&total); err != nil {
		h.deps.Logger.Error("count students failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "students_lookup_failed", "Could not load students", r)
		return
	}

	query := `SELECT s.id, s.user_id, u.email, u.display_name, s.student_id_number, s.grade_level, s.status, s.created_at
		FROM students s JOIN users u ON u.id = s.user_id
		WHERE s.tenant_id = $1 AND s.status != 'archived'`
	args := []any{tenantID}
	argIdx = 2

	if classFilter != "" {
		query += ` AND s.class_section_id = $` + strconv.Itoa(argIdx)
		args = append(args, classFilter)
		argIdx++
	}
	if search != "" {
		query += ` AND (u.display_name ILIKE $` + strconv.Itoa(argIdx) + ` OR u.email ILIKE $` + strconv.Itoa(argIdx) + `)`
		args = append(args, "%"+search+"%")
		argIdx++
	}
	if status != "" {
		query += ` AND s.status = $` + strconv.Itoa(argIdx)
		args = append(args, status)
		argIdx++
	}

	query += ` ORDER BY s.created_at DESC LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, p.PageSize, p.Offset)

	rows, err := h.deps.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		h.deps.Logger.Error("list students failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "students_lookup_failed", "Could not load students", r)
		return
	}
	defer rows.Close()

	type StudentRow struct {
		ID              string  `json:"id"`
		UserID          string  `json:"userId"`
		Email           string  `json:"email"`
		DisplayName     string  `json:"displayName"`
		StudentIDNumber *string `json:"studentIdNumber"`
		GradeLevel      *string `json:"gradeLevel"`
		Status          string  `json:"status"`
		CreatedAt       string  `json:"createdAt"`
	}

	var students []StudentRow
	for rows.Next() {
		var s StudentRow
		if err := rows.Scan(&s.ID, &s.UserID, &s.Email, &s.DisplayName, &s.StudentIDNumber, &s.GradeLevel, &s.Status, &s.CreatedAt); err != nil {
			h.deps.Logger.Error("scan student failed", "error", err)
			continue
		}
		students = append(students, s)
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(students, p, total))
}

func (h *Handler) handleCreateStudent(w http.ResponseWriter, r *http.Request) {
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
		UserID          string `json:"userId"`
		StudentIDNumber string `json:"studentIdNumber"`
		GradeLevel      string `json:"gradeLevel"`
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

	var userExists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM tenant_memberships WHERE tenant_id = $1 AND user_id = $2)`,
		tenantID, req.UserID,
	).Scan(&userExists)
	if !userExists {
		h.deps.WriteValidation(w, map[string]string{"userId": "User not found in this tenant"}, r)
		return
	}

	var alreadyExists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM students WHERE tenant_id = $1 AND user_id = $2)`,
		tenantID, req.UserID,
	).Scan(&alreadyExists)
	if alreadyExists {
		h.deps.WriteValidation(w, map[string]string{"userId": "User is already registered as a student"}, r)
		return
	}

	var studentID string
	err := h.deps.DB.QueryRowContext(r.Context(),
		`INSERT INTO students (tenant_id, user_id, student_id_number, grade_level, status)
		 VALUES ($1, $2, NULLIF($3,''), NULLIF($4,''), 'active') RETURNING id`,
		tenantID, req.UserID, strings.TrimSpace(req.StudentIDNumber), strings.TrimSpace(req.GradeLevel),
	).Scan(&studentID)
	if err != nil {
		h.deps.Logger.Error("insert student failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create student", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "students.create", "student", studentID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": studentID, "userId": req.UserID, "status": "active"})
}

func (h *Handler) handleUpdateStudent(w http.ResponseWriter, r *http.Request) {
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

	studentID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM students WHERE id = $1 AND tenant_id = $2)`,
		studentID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Student not found", r)
		return
	}

	var req struct {
		StudentIDNumber *string `json:"studentIdNumber"`
		GradeLevel      *string `json:"gradeLevel"`
		Status          *string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if req.StudentIDNumber != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE students SET student_id_number = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.StudentIDNumber), studentID)
	}
	if req.GradeLevel != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE students SET grade_level = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.GradeLevel), studentID)
	}
	if req.Status != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE students SET status = $1, updated_at = now() WHERE id = $2`, *req.Status, studentID)
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "students.update", "student", studentID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": studentID, "status": "updated"})
}

func (h *Handler) handleArchiveStudent(w http.ResponseWriter, r *http.Request) {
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

	studentID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM students WHERE id = $1 AND tenant_id = $2)`,
		studentID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Student not found", r)
		return
	}

	userID, _ := h.deps.UserIDForProfile(r.Context(), h.deps.DB, "students", studentID)

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.Logger.Error("begin tx failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive student", r)
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(),
		`UPDATE students SET status = 'archived', updated_at = now() WHERE id = $1`, studentID,
	); err != nil {
		h.deps.Logger.Error("archive student failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive student", r)
		return
	}

	// Cascade: archive the parent user iff this was their last active profile,
	// freeing the email slot for re-registration.
	cascaded, err := h.deps.CascadeArchiveUserIfOrphan(r.Context(), tx, userID)
	if err != nil {
		h.deps.Logger.Error("cascade archive user failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive student", r)
		return
	}
	if err := tx.Commit(); err != nil {
		h.deps.Logger.Error("commit archive failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive student", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "students.archive", "student", studentID)
	if cascaded {
		h.deps.Audit(r, &tenantID, auth.UserID, "users.archive_cascade", "user", userID)
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{
		"status":       "archived",
		"userArchived": cascaded,
	})
}

func (h *Handler) handleRestoreStudent(w http.ResponseWriter, r *http.Request) {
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

	studentID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM students WHERE id = $1 AND tenant_id = $2)`,
		studentID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Student not found", r)
		return
	}

	userID, _ := h.deps.UserIDForProfile(r.Context(), h.deps.DB, "students", studentID)

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore student", r)
		return
	}
	defer tx.Rollback()

	if err := h.deps.RestoreProfile(r.Context(), tx, "students", studentID, "active"); err != nil {
		h.deps.Logger.Error("restore student failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore student", r)
		return
	}

	// Restore the parent user too. If the original email is already taken,
	// surface a 409 so the admin can supply a new one.
	resolved, taken, err := h.deps.RestoreUser(r.Context(), tx, userID, "")
	if err != nil {
		h.deps.Logger.Error("restore user failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore student", r)
		return
	}
	if taken {
		h.deps.WriteValidation(w, map[string]string{
			"email": "Email " + resolved + " is already in use. Restore the user account manually with a new email first.",
		}, r)
		return
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore student", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "students.restore", "student", studentID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": studentID, "status": "active"})
}
