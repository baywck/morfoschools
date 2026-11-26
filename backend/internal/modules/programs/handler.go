package programs

import (
	"net/http"

	"morfoschools/backend/internal/platform/httpx"
)

func (h *Handler) RegisterProgramRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/programs", h.handleListPrograms)
	mux.HandleFunc("GET /api/v1/programs/{id}", h.handleGetProgram)
	mux.HandleFunc("POST /api/v1/programs", h.handleCreateProgram)
	mux.HandleFunc("PATCH /api/v1/programs/{id}", h.handleUpdateProgram)
	mux.HandleFunc("PATCH /api/v1/programs/{id}/archive", h.handleArchiveProgram)
	mux.HandleFunc("PATCH /api/v1/programs/{id}/publish", h.handlePublishProgram)
	mux.HandleFunc("PATCH /api/v1/programs/{id}/unpublish", h.handleUnpublishProgram)
	// Sections
	mux.HandleFunc("GET /api/v1/programs/{id}/sections", h.handleListProgramSections)
	mux.HandleFunc("POST /api/v1/programs/{id}/sections", h.handleCreateProgramSection)
	mux.HandleFunc("PATCH /api/v1/program-sections/{sectionId}", h.handleUpdateProgramSection)
	mux.HandleFunc("DELETE /api/v1/program-sections/{sectionId}", h.handleDeleteProgramSection)
	// Items
	mux.HandleFunc("POST /api/v1/program-sections/{sectionId}/items", h.handleCreateProgramItem)
	mux.HandleFunc("PATCH /api/v1/program-items/{itemId}", h.handleUpdateProgramItem)
	mux.HandleFunc("DELETE /api/v1/program-items/{itemId}", h.handleDeleteProgramItem)
	mux.HandleFunc("PATCH /api/v1/programs/{id}/reorder", h.handleReorderProgram)
	// Assignments (gate: which classes/students get this program)
	mux.HandleFunc("GET /api/v1/programs/{id}/assignments", h.handleListProgramAssignments)
	mux.HandleFunc("POST /api/v1/programs/{id}/assignments", h.handleCreateProgramAssignment)
	mux.HandleFunc("DELETE /api/v1/program-assignments/{assignmentId}", h.handleDeleteProgramAssignment)
	mux.HandleFunc("PATCH /api/v1/program-assignments/{assignmentId}", h.handleUpdateProgramAssignment)
	mux.HandleFunc("POST /api/v1/programs/{id}/assignments/open-now", h.handleOpenAllProgramAssignments)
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
	auth := h.deps.AuthFromContext(r)
	ownerUserID := auth.UserID
	if auth.ProgramAdmin {
		ownerUserID = ""
	}
	programs, total, err := h.programService.List(r.Context(), tenantID, ProgramListFilter{
		Search:      httpx.QueryString(r, "search", ""),
		Status:      httpx.QueryString(r, "status", ""),
		OwnerUserID: ownerUserID,
		Limit:       p.PageSize,
		Offset:      p.Offset,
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
	if req.GradeLevel != "" {
		if fields := h.deps.ValidateGradeLevel(r.Context(), tenantID, req.GradeLevel); len(fields) > 0 {
			h.deps.WriteValidation(w, fields, r)
			return
		}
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
	p, ok := h.requireProgramAccess(w, r, tenantID, programID)
	if !ok {
		return
	}
	// Published metadata is frozen; students see what the teacher published.
	if !h.requireDraftProgram(w, r, p) {
		return
	}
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
	if req.GradeLevel != nil && *req.GradeLevel != "" {
		if fields := h.deps.ValidateGradeLevel(r.Context(), tenantID, *req.GradeLevel); len(fields) > 0 {
			h.deps.WriteValidation(w, fields, r)
			return
		}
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
	p, ok := h.requireProgramAccess(w, r, tenantID, programID)
	if !ok {
		return
	}
	if !h.requireDraftProgram(w, r, p) {
		return
	}
	if fields := validateProgramForPublish(h.deps.DB, tenantID, programID); len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}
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

// --- Unpublish Program ---

// handleUnpublishProgram reopens a published program for structural editing.
// Students lose access while it is draft, but enrollments and progress are
// kept, so republishing restores them exactly.
func (h *Handler) handleUnpublishProgram(w http.ResponseWriter, r *http.Request) {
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
	if _, ok := h.requireProgramAccess(w, r, tenantID, programID); !ok {
		return
	}
	if err := h.programService.Unpublish(r.Context(), tenantID, programID); err != nil {
		if h.writeServiceError(w, r, err, "Program not found") {
			return
		}
		h.deps.WriteError(w, http.StatusInternalServerError, "unpublish_failed", "Could not unpublish program", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.unpublish", "program", programID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": programID, "status": "draft"})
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
	if _, ok := h.requireProgramAccess(w, r, tenantID, programID); !ok {
		return
	}
	var activeTargets bool
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM program_assignments WHERE tenant_id = $1 AND program_id = $2 AND status = 'active')`,
		tenantID, programID).Scan(&activeTargets); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive program", r)
		return
	}
	if activeTargets {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", "End active enrollment targets before archiving the program", r)
		return
	}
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
	if _, ok := h.requireProgramAccess(w, r, tenantID, programID); !ok {
		return
	}
	sections, err := h.programService.ListSections(r.Context(), tenantID, programID)
	if err != nil {
		h.deps.Logger.Error("list program sections failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "sections_lookup_failed", "Could not load sections", r)
		return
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
	p, ok := h.requireProgramAccess(w, r, tenantID, programID)
	if !ok || !h.requireDraftProgram(w, r, p) {
		return
	}
	var req struct {
		Title      string `json:"title"`
		UnlockMode string `json:"unlockMode"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	section, err := h.programService.CreateSection(r.Context(), tenantID, programID, CreateProgramSectionInput(req))
	if err != nil {
		if h.writeServiceError(w, r, err, "Section not found") {
			return
		}
		h.deps.Logger.Error("insert program section failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create section", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.create_section", "program_section", section.ID)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": section.ID, "title": section.Title, "sortOrder": section.SortOrder})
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
	p, ok := h.requireSectionAccess(w, r, tenantID, sectionID)
	if !ok || !h.requireDraftProgram(w, r, p) {
		return
	}
	var req struct {
		Title      *string `json:"title"`
		SortOrder  *int    `json:"sortOrder"`
		UnlockMode *string `json:"unlockMode"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if err := h.programService.UpdateSection(r.Context(), tenantID, sectionID, UpdateProgramSectionInput(req)); err != nil {
		h.deps.Logger.Error("update program section failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update section", r)
		return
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
	p, ok := h.requireSectionAccess(w, r, tenantID, sectionID)
	if !ok || !h.requireDraftProgram(w, r, p) {
		return
	}
	if err := h.programService.DeleteSection(r.Context(), tenantID, sectionID); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not delete section", r)
		return
	}
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.delete_section", "program_section", sectionID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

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
	p, ok := h.requireSectionAccess(w, r, tenantID, sectionID)
	if !ok || !h.requireDraftProgram(w, r, p) {
		return
	}
	var req struct {
		ItemType   string `json:"itemType"`
		ItemID     string `json:"itemId"`
		IsRequired *bool  `json:"isRequired"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if fields := validateProgramItemReference(h.deps.DB, tenantID, req.ItemType, req.ItemID, p.ID); len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}
	item, err := h.programService.CreateItem(r.Context(), tenantID, sectionID, CreateProgramItemInput(req))
	if err != nil {
		if h.writeServiceError(w, r, err, "Section not found") {
			return
		}
		h.deps.Logger.Error("insert program item failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create item", r)
		return
	}
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.create_item", "program_item", item.ID)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": item.ID, "itemType": item.ItemType, "sortOrder": item.SortOrder})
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
	p, ok := h.requireItemAccess(w, r, tenantID, itemID)
	if !ok || !h.requireDraftProgram(w, r, p) {
		return
	}
	var req struct {
		SortOrder  *int  `json:"sortOrder"`
		IsRequired *bool `json:"isRequired"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if err := h.programService.UpdateItem(r.Context(), tenantID, itemID, UpdateProgramItemInput(req)); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update item", r)
		return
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
	p, ok := h.requireItemAccess(w, r, tenantID, itemID)
	if !ok || !h.requireDraftProgram(w, r, p) {
		return
	}
	if err := h.programService.DeleteItem(r.Context(), tenantID, itemID); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not delete item", r)
		return
	}
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.delete_item", "program_item", itemID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}
