package programs

import (
	"encoding/json"
	"net/http"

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

	sections, err := h.programService.ListSections(r.Context(), tenantID, r.PathValue("id"))
	if err != nil {
		h.deps.Logger.Error("list program sections failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "sections_lookup_failed", "Could not load sections", r)
		return
	}

	response := make([]map[string]any, 0, len(sections))
	for _, s := range sections {
		section := map[string]any{
			"id": s.ID, "title": s.Title, "sortOrder": s.SortOrder,
			"unlockMode": s.UnlockMode, "isRequired": s.IsRequired, "items": nil,
		}
		if s.ItemsJSON != nil {
			var items []map[string]any
			if err := jsonUnmarshal([]byte(*s.ItemsJSON), &items); err == nil {
				section["items"] = items
			}
		}
		if section["items"] == nil {
			section["items"] = []map[string]any{}
		}
		response = append(response, section)
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"data": response})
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

	var req struct {
		Title      string `json:"title"`
		UnlockMode string `json:"unlockMode"`
		IsRequired *bool  `json:"isRequired"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	section, err := h.programService.CreateSection(r.Context(), tenantID, r.PathValue("id"), CreateProgramSectionInput(req))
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
	item, err := h.programService.CreateItem(r.Context(), tenantID, r.PathValue("sectionId"), CreateProgramItemInput(req))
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
	if err := h.programService.DeleteItem(r.Context(), tenantID, itemID); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not delete item", r)
		return
	}
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.delete_item", "program_item", itemID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}
