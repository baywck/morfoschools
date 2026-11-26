package courses

import (
	"net/http"
	"strings"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
	"morfoschools/backend/internal/platform/httpx"
)

// validateGradeLevel applies the tenant education-profile check to a course
// grade. Grade is optional metadata: an empty value is always accepted.
func (h *Handler) validateGradeLevel(r *http.Request, tenantID, gradeLevel string) map[string]string {
	if strings.TrimSpace(gradeLevel) == "" || h.deps.ValidateGradeLevel == nil {
		return nil
	}
	return h.deps.ValidateGradeLevel(r.Context(), tenantID, gradeLevel)
}

func (h *Handler) RegisterCourseRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/courses", h.handleListCourses)
	mux.HandleFunc("POST /api/v1/courses", h.handleCreateCourse)
	mux.HandleFunc("PATCH /api/v1/courses/{id}", h.handleUpdateCourse)
	mux.HandleFunc("PATCH /api/v1/courses/{id}/archive", h.handleArchiveCourse)
	mux.HandleFunc("PATCH /api/v1/courses/{id}/publish", h.handlePublishCourse)
	mux.HandleFunc("PATCH /api/v1/courses/{id}/unpublish", h.handleUnpublishCourse)

	// Builder (teacher authoring)
	mux.HandleFunc("GET /api/v1/courses/{id}", h.handleGetCourseDetail)
	mux.HandleFunc("POST /api/v1/courses/{id}/modules", h.handleCreateModule)
	mux.HandleFunc("PATCH /api/v1/course-modules/{id}", h.handleUpdateModule)
	mux.HandleFunc("DELETE /api/v1/course-modules/{id}", h.handleDeleteModule)
	mux.HandleFunc("POST /api/v1/course-modules/{id}/lessons", h.handleCreateLesson)
	mux.HandleFunc("PATCH /api/v1/course-lessons/{id}", h.handleUpdateLesson)
	mux.HandleFunc("DELETE /api/v1/course-lessons/{id}", h.handleDeleteLesson)
	mux.HandleFunc("PATCH /api/v1/courses/{id}/reorder", h.handleReorderCourse)
	mux.HandleFunc("POST /api/v1/courses/{id}/resources", h.handleCreateResource)
	mux.HandleFunc("DELETE /api/v1/course-resources/{id}", h.handleDeleteResource)
	mux.HandleFunc("POST /api/v1/courses/{id}/uploads", h.handleUploadCourseFile)
	mux.HandleFunc("GET /api/v1/video-meta", h.handleVideoMeta)
	mux.HandleFunc("GET /api/v1/document-check", h.handleDocumentCheck)

	// Submissions review (teacher)
	mux.HandleFunc("GET /api/v1/courses/{id}/submissions", h.handleListCourseSubmissions)
	mux.HandleFunc("PATCH /api/v1/course-submissions/{id}/review", h.handleReviewSubmission)

	// Student learning surface
	mux.HandleFunc("GET /api/v1/my/courses", h.handleMyCourses)
	mux.HandleFunc("GET /api/v1/my/courses/{id}", h.handleMyCourseDetail)
	mux.HandleFunc("POST /api/v1/my/lessons/{lessonId}/complete", h.handleCompleteLesson)
	mux.HandleFunc("GET /api/v1/my/lessons/{lessonId}/document", h.handleLessonDocument)
	mux.HandleFunc("POST /api/v1/my/lessons/{lessonId}/submission", h.handleSubmitAssignment)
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
		GradeLevel  string `json:"gradeLevel"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if fields := h.validateGradeLevel(r, tenantID, req.GradeLevel); len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	course, err := h.courseService.Create(r.Context(), tenantID, CreateCourseInput{
		Title:       req.Title,
		Description: req.Description,
		SubjectID:   req.SubjectID,
		GradeLevel:  req.GradeLevel,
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
	if !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) || !h.requireDraftCourse(w, r, tenantID, courseID) {
		return
	}
	var req struct {
		Title       *string `json:"title"`
		Description *string `json:"description"`
		GradeLevel  *string `json:"gradeLevel"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if req.GradeLevel != nil {
		if fields := h.validateGradeLevel(r, tenantID, *req.GradeLevel); len(fields) > 0 {
			h.deps.WriteValidation(w, fields, r)
			return
		}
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
	if !h.requireCourse(w, r, courseID, collabdomain.ActionManage) {
		return
	}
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

func (h *Handler) handleUnpublishCourse(w http.ResponseWriter, r *http.Request) {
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
	if !h.requireCourse(w, r, courseID, collabdomain.ActionManage) {
		return
	}
	if err := h.courseService.Unpublish(r.Context(), tenantID, courseID); err != nil {
		if h.writeServiceError(w, r, err, "Course not found") {
			return
		}
		h.deps.Logger.Error("unpublish course failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "unpublish_failed", "Could not unpublish course", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "courses.unpublish", "course", courseID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": courseID, "status": "draft"})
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
	if !h.requireCourse(w, r, courseID, collabdomain.ActionDelete) {
		return
	}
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
