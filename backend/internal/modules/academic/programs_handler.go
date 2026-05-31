package academic

import (
	"encoding/json"
	"net/http"
	"strings"

	"morfoschools/backend/internal/platform/httpx"
)

var jsonUnmarshal = json.Unmarshal

func (h *Handler) RegisterProgramRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/programs", h.handleListPrograms)
	mux.HandleFunc("POST /api/v1/programs", h.handleCreateProgram)
	mux.HandleFunc("PATCH /api/v1/programs/{id}", h.handleUpdateProgram)
	mux.HandleFunc("PATCH /api/v1/programs/{id}/archive", h.handleArchiveProgram)
	mux.HandleFunc("PATCH /api/v1/programs/{id}/publish", h.handlePublishProgram)
	// Sections
	mux.HandleFunc("GET /api/v1/programs/{id}/sections", h.handleListProgramSections)
	mux.HandleFunc("POST /api/v1/programs/{id}/sections", h.handleCreateProgramSection)
	mux.HandleFunc("PATCH /api/v1/program-sections/{sectionId}", h.handleUpdateProgramSection)
	mux.HandleFunc("DELETE /api/v1/program-sections/{sectionId}", h.handleDeleteProgramSection)
	// Items
	mux.HandleFunc("POST /api/v1/program-sections/{sectionId}/items", h.handleCreateProgramItem)
	mux.HandleFunc("PATCH /api/v1/program-items/{itemId}", h.handleUpdateProgramItem)
	mux.HandleFunc("DELETE /api/v1/program-items/{itemId}", h.handleDeleteProgramItem)
}

// --- List Programs ---

func (h *Handler) handleListPrograms(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	programs, total, err := h.programService.List(r.Context(), tenantID, ProgramListFilter{
		Search: httpx.QueryString(r, "search", ""),
		Status: httpx.QueryString(r, "status", ""),
		Limit:  p.PageSize,
		Offset: p.Offset,
	})
	if err != nil {
		h.deps.Logger.Error("list programs failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "programs_lookup_failed", "Could not load programs", r)
		return
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(programs, p, total))
}

// --- Create Program ---

func (h *Handler) handleCreateProgram(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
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
		Title       string `json:"title"`
		Description string `json:"description"`
		Kind        string `json:"kind"`
		GradeLevel  string `json:"gradeLevel"`
		SubjectID   string `json:"subjectId"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	program, err := h.programService.Create(r.Context(), tenantID, CreateProgramInput{
		Title:       req.Title,
		Description: req.Description,
		Kind:        req.Kind,
		GradeLevel:  req.GradeLevel,
		SubjectID:   req.SubjectID,
		UserID:      auth.UserID,
	})
	if err != nil {
		if h.writeServiceError(w, r, err, "Program not found") {
			return
		}
		h.deps.Logger.Error("insert program failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create program", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "programs.create", "program", program.ID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{
		"id":     program.ID,
		"title":  program.Title,
		"kind":   program.Kind,
		"status": program.Status,
	})
}

// --- Update Program ---

func (h *Handler) handleUpdateProgram(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	programID := r.PathValue("id")
	var req struct {
		Title       *string `json:"title"`
		Description *string `json:"description"`
		Kind        *string `json:"kind"`
		GradeLevel  *string `json:"gradeLevel"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if err := h.programService.Update(r.Context(), tenantID, programID, UpdateProgramInput(req)); err != nil {
		if h.writeServiceError(w, r, err, "Program not found") {
			return
		}
		h.deps.Logger.Error("update program failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update program", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.update", "program", programID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": programID, "status": "updated"})
}

// --- Publish Program ---

func (h *Handler) handlePublishProgram(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	programID := r.PathValue("id")
	if err := h.programService.Publish(r.Context(), tenantID, programID); err != nil {
		if h.writeServiceError(w, r, err, "Program not found") {
			return
		}
		h.deps.WriteError(w, http.StatusInternalServerError, "publish_failed", "Could not publish program", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.publish", "program", programID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": programID, "status": "published"})
}

// --- Archive Program ---

func (h *Handler) handleArchiveProgram(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	programID := r.PathValue("id")
	if err := h.programService.Archive(r.Context(), tenantID, programID); err != nil {
		if h.writeServiceError(w, r, err, "Program not found") {
			return
		}
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive program", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.archive", "program", programID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "archived"})
}

// --- Program Sections ---

func (h *Handler) handleListProgramSections(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	programID := r.PathValue("id")

	rows, err := h.deps.DB.QueryContext(r.Context(),
		`SELECT ps.id, ps.title, ps.sort_order, ps.unlock_mode, ps.is_required,
		 (SELECT json_agg(json_build_object('id', pi.id, 'itemType', pi.item_type, 'itemId', pi.item_id, 'sortOrder', pi.sort_order, 'isRequired', pi.is_required, 'passingGrade', pi.passing_grade, 'maxAttempts', pi.max_attempts) ORDER BY pi.sort_order)
		  FROM program_items pi WHERE pi.section_id = ps.id) as items
		 FROM program_sections ps
		 WHERE ps.program_id = $1 AND ps.tenant_id = $2
		 ORDER BY ps.sort_order`,
		programID, tenantID,
	)
	if err != nil {
		h.deps.Logger.Error("list program sections failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "sections_lookup_failed", "Could not load sections", r)
		return
	}
	defer rows.Close()

	type SectionRow struct {
		ID         string  `json:"id"`
		Title      string  `json:"title"`
		SortOrder  int     `json:"sortOrder"`
		UnlockMode string  `json:"unlockMode"`
		IsRequired bool    `json:"isRequired"`
		Items      *string `json:"items"`
	}

	var sections []map[string]any
	for rows.Next() {
		var s SectionRow
		if err := rows.Scan(&s.ID, &s.Title, &s.SortOrder, &s.UnlockMode, &s.IsRequired, &s.Items); err != nil {
			continue
		}
		section := map[string]any{
			"id": s.ID, "title": s.Title, "sortOrder": s.SortOrder,
			"unlockMode": s.UnlockMode, "isRequired": s.IsRequired, "items": nil,
		}
		if s.Items != nil {
			// Parse JSON array
			var items []map[string]any
			if err := jsonUnmarshal([]byte(*s.Items), &items); err == nil {
				section["items"] = items
			}
		}
		if section["items"] == nil {
			section["items"] = []map[string]any{}
		}
		sections = append(sections, section)
	}
	if sections == nil {
		sections = []map[string]any{}
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"data": sections})
}

func (h *Handler) handleCreateProgramSection(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	programID := r.PathValue("id")

	var req struct {
		Title      string `json:"title"`
		UnlockMode string `json:"unlockMode"`
		IsRequired *bool  `json:"isRequired"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		h.deps.WriteValidation(w, map[string]string{"title": "Title is required"}, r)
		return
	}
	if req.UnlockMode == "" {
		req.UnlockMode = "sequential"
	}
	isRequired := true
	if req.IsRequired != nil {
		isRequired = *req.IsRequired
	}

	// Get next sort order
	var maxOrder int
	_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT COALESCE(MAX(sort_order), 0) FROM program_sections WHERE program_id = $1`, programID).Scan(&maxOrder)

	var sectionID string
	err := h.deps.DB.QueryRowContext(r.Context(),
		`INSERT INTO program_sections (tenant_id, program_id, title, sort_order, unlock_mode, is_required)
		 VALUES ($1, $2, $3, $4, $5, $6) RETURNING id`,
		tenantID, programID, req.Title, maxOrder+1, req.UnlockMode, isRequired,
	).Scan(&sectionID)
	if err != nil {
		h.deps.Logger.Error("insert program section failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create section", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.create_section", "program_section", sectionID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": sectionID, "title": req.Title, "sortOrder": maxOrder + 1})
}

func (h *Handler) handleUpdateProgramSection(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	sectionID := r.PathValue("sectionId")

	var req struct {
		Title      *string `json:"title"`
		SortOrder  *int    `json:"sortOrder"`
		UnlockMode *string `json:"unlockMode"`
		IsRequired *bool   `json:"isRequired"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if req.Title != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE program_sections SET title = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, strings.TrimSpace(*req.Title), sectionID, tenantID)
	}
	if req.SortOrder != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE program_sections SET sort_order = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *req.SortOrder, sectionID, tenantID)
	}
	if req.UnlockMode != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE program_sections SET unlock_mode = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *req.UnlockMode, sectionID, tenantID)
	}
	if req.IsRequired != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE program_sections SET is_required = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *req.IsRequired, sectionID, tenantID)
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": sectionID, "status": "updated"})
}

func (h *Handler) handleDeleteProgramSection(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	sectionID := r.PathValue("sectionId")
	_, _ = h.deps.DB.ExecContext(r.Context(), `DELETE FROM program_sections WHERE id = $1 AND tenant_id = $2`, sectionID, tenantID)

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.delete_section", "program_section", sectionID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

// --- Program Items ---

func (h *Handler) handleCreateProgramItem(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	sectionID := r.PathValue("sectionId")

	var req struct {
		ItemType     string `json:"itemType"`
		ItemID       string `json:"itemId"`
		IsRequired   *bool  `json:"isRequired"`
		PassingGrade *int   `json:"passingGrade"`
		MaxAttempts  *int   `json:"maxAttempts"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	fields := map[string]string{}
	if req.ItemType != "course" && req.ItemType != "exam" {
		fields["itemType"] = "Must be 'course' or 'exam'"
	}
	if strings.TrimSpace(req.ItemID) == "" {
		fields["itemId"] = "Item ID is required"
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}

	// Get program_id from section
	var programID string
	err := h.deps.DB.QueryRowContext(r.Context(), `SELECT program_id FROM program_sections WHERE id = $1 AND tenant_id = $2`, sectionID, tenantID).Scan(&programID)
	if err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Section not found", r)
		return
	}

	isRequired := true
	if req.IsRequired != nil {
		isRequired = *req.IsRequired
	}
	maxAttempts := 1
	if req.MaxAttempts != nil {
		maxAttempts = *req.MaxAttempts
	}

	var maxOrder int
	_ = h.deps.DB.QueryRowContext(r.Context(), `SELECT COALESCE(MAX(sort_order), 0) FROM program_items WHERE section_id = $1`, sectionID).Scan(&maxOrder)

	var itemID string
	err = h.deps.DB.QueryRowContext(r.Context(),
		`INSERT INTO program_items (tenant_id, program_id, section_id, item_type, item_id, sort_order, is_required, passing_grade, max_attempts)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9) RETURNING id`,
		tenantID, programID, sectionID, req.ItemType, req.ItemID, maxOrder+1, isRequired, req.PassingGrade, maxAttempts,
	).Scan(&itemID)
	if err != nil {
		h.deps.Logger.Error("insert program item failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create item", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.create_item", "program_item", itemID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": itemID, "itemType": req.ItemType, "sortOrder": maxOrder + 1})
}

func (h *Handler) handleUpdateProgramItem(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	itemID := r.PathValue("itemId")

	var req struct {
		SortOrder    *int  `json:"sortOrder"`
		IsRequired   *bool `json:"isRequired"`
		PassingGrade *int  `json:"passingGrade"`
		MaxAttempts  *int  `json:"maxAttempts"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if req.SortOrder != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE program_items SET sort_order = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *req.SortOrder, itemID, tenantID)
	}
	if req.IsRequired != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE program_items SET is_required = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *req.IsRequired, itemID, tenantID)
	}
	if req.PassingGrade != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE program_items SET passing_grade = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *req.PassingGrade, itemID, tenantID)
	}
	if req.MaxAttempts != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE program_items SET max_attempts = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, *req.MaxAttempts, itemID, tenantID)
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": itemID, "status": "updated"})
}

func (h *Handler) handleDeleteProgramItem(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	itemID := r.PathValue("itemId")
	_, _ = h.deps.DB.ExecContext(r.Context(), `DELETE FROM program_items WHERE id = $1 AND tenant_id = $2`, itemID, tenantID)

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.delete_item", "program_item", itemID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}
