package academic

import (
	"net/http"

	"morfoschools/backend/internal/platform/httpx"
)

func (h *Handler) RegisterClassSectionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/class-sections", h.handleListClassSections)
	mux.HandleFunc("POST /api/v1/class-sections", h.handleCreateClassSection)
	mux.HandleFunc("PATCH /api/v1/class-sections/{id}", h.handleUpdateClassSection)
	mux.HandleFunc("PATCH /api/v1/class-sections/{id}/archive", h.handleArchiveClassSection)
}

func (h *Handler) handleListClassSections(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	sections, total, err := h.classSectionService.List(r.Context(), tenantID, ClassSectionListFilter{
		Search: httpx.QueryString(r, "search", ""),
		Status: httpx.QueryString(r, "status", ""),
		Limit:  p.PageSize,
		Offset: p.Offset,
	})
	if err != nil {
		h.deps.Logger.Error("list class sections failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "class_sections_lookup_failed", "Could not load class sections", r)
		return
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(sections, p, total))
}

func (h *Handler) handleCreateClassSection(w http.ResponseWriter, r *http.Request) {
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
		Name              string  `json:"name"`
		GradeLevel        string  `json:"gradeLevel"`
		AcademicYearID    string  `json:"academicYearId"`
		HomeroomTeacherID *string `json:"homeroomTeacherId"`
		Capacity          *int    `json:"capacity"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	section, err := h.classSectionService.Create(r.Context(), tenantID, CreateClassSectionInput(req))
	if err != nil {
		if h.writeServiceError(w, r, err, "Class section not found") {
			return
		}
		h.deps.Logger.Error("insert class section failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create class section", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "class_sections.create", "class_section", section.ID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": section.ID, "name": section.Name, "gradeLevel": section.GradeLevel, "status": section.Status})
}

func (h *Handler) handleUpdateClassSection(w http.ResponseWriter, r *http.Request) {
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

	sectionID := r.PathValue("id")
	var req struct {
		Name              *string `json:"name"`
		GradeLevel        *string `json:"gradeLevel"`
		HomeroomTeacherID *string `json:"homeroomTeacherId"`
		Capacity          *int    `json:"capacity"`
		Status            *string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if err := h.classSectionService.Update(r.Context(), tenantID, sectionID, UpdateClassSectionInput(req)); err != nil {
		if h.writeServiceError(w, r, err, "Class section not found") {
			return
		}
		h.deps.Logger.Error("update class section failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update class section", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "class_sections.update", "class_section", sectionID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": sectionID, "status": "updated"})
}

func (h *Handler) handleArchiveClassSection(w http.ResponseWriter, r *http.Request) {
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

	sectionID := r.PathValue("id")
	if err := h.classSectionService.Archive(r.Context(), tenantID, sectionID); err != nil {
		if h.writeServiceError(w, r, err, "Class section not found") {
			return
		}
		h.deps.Logger.Error("archive class section failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive class section", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "class_sections.archive", "class_section", sectionID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "archived"})
}
