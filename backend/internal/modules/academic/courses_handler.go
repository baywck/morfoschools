package academic

import (
	"net/http"

	"morfoschools/backend/internal/platform/httpx"
)

func (h *Handler) RegisterCourseRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/courses", h.handleListCourses)
	mux.HandleFunc("POST /api/v1/courses", h.handleCreateCourse)
	mux.HandleFunc("PATCH /api/v1/courses/{id}", h.handleUpdateCourse)
	mux.HandleFunc("PATCH /api/v1/courses/{id}/archive", h.handleArchiveCourse)
	mux.HandleFunc("PATCH /api/v1/courses/{id}/publish", h.handlePublishCourse)
}

func (h *Handler) handleListCourses(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "courses:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	courses, total, err := h.courseService.List(r.Context(), tenantID, CourseListFilter{
		Search: httpx.QueryString(r, "search", ""),
		Status: httpx.QueryString(r, "status", ""),
		Limit:  p.PageSize,
		Offset: p.Offset,
	})
	if err != nil {
		h.deps.Logger.Error("list courses failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "courses_lookup_failed", "Could not load courses", r)
		return
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(courses, p, total))
}

func (h *Handler) handleCreateCourse(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "courses:write") {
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
		SubjectID   string `json:"subjectId"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	course, err := h.courseService.Create(r.Context(), tenantID, CreateCourseInput{
		Title:       req.Title,
		Description: req.Description,
		SubjectID:   req.SubjectID,
		UserID:      auth.UserID,
	})
	if err != nil {
		if h.writeServiceError(w, r, err, "Course not found") {
			return
		}
		h.deps.Logger.Error("insert course failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create course", r)
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "courses.create", "course", course.ID)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": course.ID, "title": course.Title, "status": course.Status})
}

func (h *Handler) handleUpdateCourse(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "courses:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	courseID := r.PathValue("id")
	var req struct {
		Title       *string `json:"title"`
		Description *string `json:"description"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if err := h.courseService.Update(r.Context(), tenantID, courseID, UpdateCourseInput(req)); err != nil {
		if h.writeServiceError(w, r, err, "Course not found") {
			return
		}
		h.deps.Logger.Error("update course failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update course", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "courses.update", "course", courseID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": courseID, "status": "updated"})
}

func (h *Handler) handlePublishCourse(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "courses:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	courseID := r.PathValue("id")
	if err := h.courseService.Publish(r.Context(), tenantID, courseID); err != nil {
		if h.writeServiceError(w, r, err, "Course not found") {
			return
		}
		h.deps.Logger.Error("publish course failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "publish_failed", "Could not publish course", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "courses.publish", "course", courseID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": courseID, "status": "published"})
}

func (h *Handler) handleArchiveCourse(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "courses:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	courseID := r.PathValue("id")
	if err := h.courseService.Archive(r.Context(), tenantID, courseID); err != nil {
		if h.writeServiceError(w, r, err, "Course not found") {
			return
		}
		h.deps.Logger.Error("archive course failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive course", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "courses.archive", "course", courseID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "archived"})
}
