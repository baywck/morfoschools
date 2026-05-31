package subjects

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	domainsubjects "morfoschools/backend/internal/domain/subjects"
	"morfoschools/backend/internal/platform/httpx"
)

type AuthContext struct {
	UserID string
}

type Deps struct {
	DB                     *sql.DB
	Logger                 *slog.Logger
	RequirePermission      func(http.ResponseWriter, *http.Request, string) bool
	RequireEffectiveTenant func(http.ResponseWriter, *http.Request) string
	RequireCSRF            func(http.ResponseWriter, *http.Request) bool
	AuthFromContext        func(r *http.Request) AuthContext
	Audit                  func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string)
	WriteJSON              func(http.ResponseWriter, int, any)
	WriteError             func(http.ResponseWriter, int, string, string, *http.Request)
	WriteValidation        func(http.ResponseWriter, map[string]string, *http.Request)
}

type Handler struct {
	deps Deps
}

func NewHandler(deps Deps) *Handler {
	return &Handler{deps: deps}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/subjects", h.handleListSubjects)
	mux.HandleFunc("POST /api/v1/subjects", h.handleCreateSubject)
	mux.HandleFunc("PATCH /api/v1/subjects/{id}", h.handleUpdateSubject)
	mux.HandleFunc("PATCH /api/v1/subjects/{id}/archive", h.handleArchiveSubject)
	mux.HandleFunc("GET /api/v1/subjects/{id}/teachers", h.handleListSubjectTeachers)
}

func (h *Handler) handleListSubjects(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")

	countQuery := `SELECT COUNT(*) FROM subjects WHERE tenant_id = $1`
	countArgs := []any{tenantID}
	argIdx := 2

	if search != "" {
		countQuery += ` AND (name ILIKE $` + strconv.Itoa(argIdx) + ` OR COALESCE(code,'') ILIKE $` + strconv.Itoa(argIdx) + `)`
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
		h.deps.Logger.Error("count subjects failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "subjects_lookup_failed", "Could not load subjects", r)
		return
	}

	query := `SELECT id, code, name, description, status, created_at FROM subjects WHERE tenant_id = $1`
	args := []any{tenantID}
	argIdx = 2

	if search != "" {
		query += ` AND (name ILIKE $` + strconv.Itoa(argIdx) + ` OR COALESCE(code,'') ILIKE $` + strconv.Itoa(argIdx) + `)`
		args = append(args, "%"+search+"%")
		argIdx++
	}
	if status != "" {
		query += ` AND status = $` + strconv.Itoa(argIdx)
		args = append(args, status)
		argIdx++
	}

	query += ` ORDER BY name ASC LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, p.PageSize, p.Offset)

	rows, err := h.deps.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		h.deps.Logger.Error("list subjects failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "subjects_lookup_failed", "Could not load subjects", r)
		return
	}
	defer rows.Close()

	type SubjectRow struct {
		ID          string  `json:"id"`
		Code        string  `json:"code"`
		Name        string  `json:"name"`
		Description *string `json:"description"`
		Status      string  `json:"status"`
		CreatedAt   string  `json:"createdAt"`
	}

	var subjects []SubjectRow
	for rows.Next() {
		var s SubjectRow
		if err := rows.Scan(&s.ID, &s.Code, &s.Name, &s.Description, &s.Status, &s.CreatedAt); err != nil {
			continue
		}
		subjects = append(subjects, s)
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(subjects, p, total))
}

func (h *Handler) handleCreateSubject(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:write") {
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
		Code        string `json:"code"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	fields := map[string]string{}
	req.Code = strings.TrimSpace(req.Code)
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		fields["name"] = "Name is required"
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}

	req.Code = domainsubjects.SlugifyName(req.Name)

	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM subjects WHERE tenant_id = $1 AND lower(name) = lower($2) AND status != 'archived')`, tenantID, req.Name).Scan(&exists)
	if exists {
		h.deps.WriteValidation(w, map[string]string{"name": "Subject already exists"}, r)
		return
	}
	_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM subjects WHERE tenant_id = $1 AND code = $2 AND status != 'archived')`, tenantID, req.Code).Scan(&exists)
	if exists {
		h.deps.WriteValidation(w, map[string]string{"name": "Subject already exists"}, r)
		return
	}

	var subjectID string
	err := h.deps.DB.QueryRowContext(r.Context(),
		`INSERT INTO subjects (tenant_id, code, name, description, status) VALUES ($1, $2, $3, NULLIF($4,''), 'active') RETURNING id`,
		tenantID, req.Code, req.Name, strings.TrimSpace(req.Description),
	).Scan(&subjectID)
	if err != nil {
		h.deps.Logger.Error("insert subject failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create subject", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "subjects.create", "subject", subjectID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": subjectID, "code": req.Code, "name": req.Name, "status": "active"})
}

func (h *Handler) handleUpdateSubject(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	subjectID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM subjects WHERE id = $1 AND tenant_id = $2)`, subjectID, tenantID).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Subject not found", r)
		return
	}

	var req struct {
		Name        *string `json:"name"`
		Code        *string `json:"code"`
		Description *string `json:"description"`
		Status      *string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" {
			h.deps.WriteValidation(w, map[string]string{"name": "Name is required"}, r)
			return
		}
		code := domainsubjects.SlugifyName(name)
		var duplicate bool
		_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM subjects WHERE tenant_id = $1 AND id != $2 AND (lower(name) = lower($3) OR code = $4) AND status != 'archived')`, tenantID, subjectID, name, code).Scan(&duplicate)
		if duplicate {
			h.deps.WriteValidation(w, map[string]string{"name": "Subject already exists"}, r)
			return
		}
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE subjects SET name = $1, code = $2, updated_at = now() WHERE id = $3`, name, code, subjectID)
	}
	if req.Description != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE subjects SET description = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.Description), subjectID)
	}
	if req.Status != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE subjects SET status = $1, updated_at = now() WHERE id = $2`, *req.Status, subjectID)
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "subjects.update", "subject", subjectID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": subjectID, "status": "updated"})
}

func (h *Handler) handleArchiveSubject(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	subjectID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT EXISTS(SELECT 1 FROM subjects WHERE id = $1 AND tenant_id = $2)`, subjectID, tenantID).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Subject not found", r)
		return
	}

	_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE subjects SET status = 'archived', updated_at = now() WHERE id = $1`, subjectID)

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "subjects.archive", "subject", subjectID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "archived"})
}

func (h *Handler) handleListSubjectTeachers(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	subjectID := r.PathValue("id")

	rows, err := h.deps.DB.QueryContext(r.Context(),
		`SELECT u.id, u.display_name FROM teacher_subjects ts
		 JOIN teachers t ON t.id = ts.teacher_id
		 JOIN users u ON u.id = t.user_id
		 WHERE ts.tenant_id = $1 AND ts.subject_id = $2 AND ts.status = 'active'
		 ORDER BY u.display_name`,
		tenantID, subjectID,
	)
	if err != nil {
		h.deps.Logger.Error("list subject teachers failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "lookup_failed", "Could not load teachers", r)
		return
	}
	defer rows.Close()

	type TeacherRef struct {
		ID          string `json:"id"`
		DisplayName string `json:"displayName"`
	}

	var teachers []TeacherRef
	for rows.Next() {
		var t TeacherRef
		if err := rows.Scan(&t.ID, &t.DisplayName); err != nil {
			continue
		}
		teachers = append(teachers, t)
	}
	if teachers == nil {
		teachers = []TeacherRef{}
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"data": teachers})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
