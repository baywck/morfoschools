package courses

import (
	"database/sql"
	"errors"
	"net/http"
	neturl "net/url"
	"strconv"
	"strings"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
)

func ValidContentType(s string) bool {
	switch s {
	case "text", "video", "document", "link", "assignment":
		return true
	}
	return false
}

func ValidCompletionMode(s string) bool {
	switch s {
	case "manual", "timer", "video_end", "read_through":
		return true
	}
	return false
}

// ValidPublicURL rejects non-http(s) URLs. Lesson/resource URLs are rendered
// as <a href>/iframe/video src for students — javascript: and friends must
// never be storable.
func ValidPublicURL(s string) bool {
	u, err := neturl.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// requireWriteAccess bundles the permission/tenant/CSRF preamble every
// builder mutation shares. Returns ("", "") when a response was written.
func (h *Handler) requireWriteAccess(w http.ResponseWriter, r *http.Request) (tenantID, userID string) {
	if !h.deps.RequirePermission(w, r, "courses:write") {
		return "", ""
	}
	tenantID = h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return "", ""
	}
	if !h.deps.RequireCSRF(w, r) {
		return "", ""
	}
	return tenantID, h.deps.AuthFromContext(r).UserID
}

func (h *Handler) handleGetCourseDetail(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "courses:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	courseID := r.PathValue("id")
	if !h.requireCourse(w, r, courseID, collabdomain.ActionRead) {
		return
	}
	detail, err := loadCourseDetail(r.Context(), h.deps.DB, tenantID, courseID)
	if errors.Is(err, sql.ErrNoRows) {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Course not found", r)
		return
	}
	if err != nil {
		h.deps.Logger.Error("load course detail failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "courses_lookup_failed", "Could not load course", r)
		return
	}
	h.deps.WriteJSON(w, http.StatusOK, detail)
}

func (h *Handler) handleCreateModule(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := h.requireWriteAccess(w, r)
	if tenantID == "" {
		return
	}
	courseID := r.PathValue("id")
	if !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) || !h.requireDraftCourse(w, r, tenantID, courseID) {
		return
	}
	var req struct {
		Title       string `json:"title"`
		Description string `json:"description"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Title) == "" {
		h.deps.WriteValidation(w, map[string]string{"title": "Title is required"}, r)
		return
	}
	if ok, err := courseExists(r.Context(), h.deps.DB, tenantID, courseID); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create module", r)
		return
	} else if !ok {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Course not found", r)
		return
	}
	id, err := insertModule(r.Context(), h.deps.DB, tenantID, courseID, strings.TrimSpace(req.Title), req.Description)
	if err != nil {
		h.deps.Logger.Error("insert module failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create module", r)
		return
	}
	h.deps.Audit(r, &tenantID, userID, "courses.module_create", "course_module", id)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (h *Handler) handleUpdateModule(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := h.requireWriteAccess(w, r)
	if tenantID == "" {
		return
	}
	moduleID := r.PathValue("id")
	courseID, ok := h.courseIDForModule(w, r, tenantID, moduleID)
	if !ok || !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) || !h.requireDraftCourse(w, r, tenantID, courseID) {
		return
	}
	var req struct {
		Title       *string `json:"title"`
		Description *string `json:"description"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	var sets []string
	var args []any
	if req.Title != nil {
		if strings.TrimSpace(*req.Title) == "" {
			h.deps.WriteValidation(w, map[string]string{"title": "Title is required"}, r)
			return
		}
		args = append(args, strings.TrimSpace(*req.Title))
		sets = append(sets, "title = $1")
	}
	if req.Description != nil {
		args = append(args, *req.Description)
		sets = append(sets, "description = $"+strconv.Itoa(len(args)))
	}
	ok, err := updateByID(r.Context(), h.deps.DB, "course_modules", moduleID, tenantID, sets, args)
	if err != nil {
		h.deps.Logger.Error("update module failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update module", r)
		return
	}
	if !ok {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Module not found", r)
		return
	}
	h.deps.Audit(r, &tenantID, userID, "courses.module_update", "course_module", moduleID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": moduleID, "status": "updated"})
}

func (h *Handler) handleDeleteModule(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := h.requireWriteAccess(w, r)
	if tenantID == "" {
		return
	}
	moduleID := r.PathValue("id")
	courseID, found := h.courseIDForModule(w, r, tenantID, moduleID)
	if !found || !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) || !h.requireDraftCourse(w, r, tenantID, courseID) {
		return
	}
	ok, err := deleteByID(r.Context(), h.deps.DB, "course_modules", moduleID, tenantID)
	if err != nil {
		h.deps.Logger.Error("delete module failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not delete module", r)
		return
	}
	if !ok {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Module not found", r)
		return
	}
	h.deps.Audit(r, &tenantID, userID, "courses.module_delete", "course_module", moduleID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": moduleID, "status": "deleted"})
}

func (h *Handler) handleCreateLesson(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := h.requireWriteAccess(w, r)
	if tenantID == "" {
		return
	}
	moduleID := r.PathValue("id")
	courseID, ok := h.courseIDForModule(w, r, tenantID, moduleID)
	if !ok || !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) || !h.requireDraftCourse(w, r, tenantID, courseID) {
		return
	}
	var req struct {
		Title       string `json:"title"`
		ContentType string `json:"contentType"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	fields := map[string]string{}
	if strings.TrimSpace(req.Title) == "" {
		fields["title"] = "Title is required"
	}
	if !ValidContentType(req.ContentType) {
		fields["contentType"] = "Invalid content type"
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}
	id, err := insertLesson(r.Context(), h.deps.DB, tenantID, moduleID, strings.TrimSpace(req.Title), req.ContentType)
	if errors.Is(err, sql.ErrNoRows) {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Module not found", r)
		return
	}
	if err != nil {
		h.deps.Logger.Error("insert lesson failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create lesson", r)
		return
	}
	h.deps.Audit(r, &tenantID, userID, "courses.lesson_create", "course_lesson", id)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (h *Handler) handleUpdateLesson(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := h.requireWriteAccess(w, r)
	if tenantID == "" {
		return
	}
	lessonID := r.PathValue("id")
	courseID, ok := h.courseIDForLesson(w, r, tenantID, lessonID)
	if !ok || !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) || !h.requireDraftCourse(w, r, tenantID, courseID) {
		return
	}
	var req struct {
		Title             *string `json:"title"`
		ContentType       *string `json:"contentType"`
		Content           *string `json:"content"`
		ContentURL        *string `json:"contentUrl"`
		DurationMinutes   *int    `json:"durationMinutes"`
		CompletionMode    *string `json:"completionMode"`
		MinViewMinutes    *int    `json:"minViewMinutes"`
		HideVideoControls *bool   `json:"hideVideoControls"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	fields := map[string]string{}
	if req.Title != nil && strings.TrimSpace(*req.Title) == "" {
		fields["title"] = "Title is required"
	}
	if req.ContentType != nil && !ValidContentType(*req.ContentType) {
		fields["contentType"] = "Invalid content type"
	}
	if req.CompletionMode != nil {
		if !ValidCompletionMode(*req.CompletionMode) {
			fields["completionMode"] = "Invalid completion mode"
		} else if *req.CompletionMode == "timer" && (req.MinViewMinutes == nil || *req.MinViewMinutes < 1) {
			fields["minViewMinutes"] = "Timer mode requires minViewMinutes >= 1"
		}
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}

	var sets []string
	var args []any
	add := func(col string, val any) {
		args = append(args, val)
		sets = append(sets, col+" = $"+strconv.Itoa(len(args)))
	}
	if req.Title != nil {
		add("title", strings.TrimSpace(*req.Title))
	}
	if req.ContentType != nil {
		add("content_type", *req.ContentType)
	}
	if req.Content != nil {
		add("content", *req.Content)
	}
	if req.ContentURL != nil {
		if trimmed := strings.TrimSpace(*req.ContentURL); trimmed != "" && !ValidPublicURL(trimmed) {
			h.deps.WriteValidation(w, map[string]string{"contentUrl": "URL harus http atau https"}, r)
			return
		}
		add("content_url", strings.TrimSpace(*req.ContentURL))
	}
	if req.DurationMinutes != nil {
		add("duration_minutes", *req.DurationMinutes)
	}
	if req.CompletionMode != nil {
		add("completion_mode", *req.CompletionMode)
	}
	if req.MinViewMinutes != nil {
		add("min_view_minutes", *req.MinViewMinutes)
	}
	if req.HideVideoControls != nil {
		add("hide_video_controls", *req.HideVideoControls)
	}
	ok, err := updateByID(r.Context(), h.deps.DB, "course_lessons", lessonID, tenantID, sets, args)
	if err != nil {
		h.deps.Logger.Error("update lesson failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update lesson", r)
		return
	}
	if !ok {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Lesson not found", r)
		return
	}
	h.deps.Audit(r, &tenantID, userID, "courses.lesson_update", "course_lesson", lessonID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": lessonID, "status": "updated"})
}

func (h *Handler) handleDeleteLesson(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := h.requireWriteAccess(w, r)
	if tenantID == "" {
		return
	}
	lessonID := r.PathValue("id")
	courseID, found := h.courseIDForLesson(w, r, tenantID, lessonID)
	if !found || !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) || !h.requireDraftCourse(w, r, tenantID, courseID) {
		return
	}
	ok, err := deleteByID(r.Context(), h.deps.DB, "course_lessons", lessonID, tenantID)
	if err != nil {
		h.deps.Logger.Error("delete lesson failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not delete lesson", r)
		return
	}
	if !ok {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Lesson not found", r)
		return
	}
	h.deps.Audit(r, &tenantID, userID, "courses.lesson_delete", "course_lesson", lessonID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": lessonID, "status": "deleted"})
}

func (h *Handler) handleReorderCourse(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := h.requireWriteAccess(w, r)
	if tenantID == "" {
		return
	}
	courseID := r.PathValue("id")
	if !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) || !h.requireDraftCourse(w, r, tenantID, courseID) {
		return
	}
	var req struct {
		Modules []reorderModule `json:"modules"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	err := reorderCourse(r.Context(), h.deps.DB, tenantID, courseID, req.Modules)
	if errors.Is(err, sql.ErrNoRows) {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Module or lesson not found in this course", r)
		return
	}
	if err != nil {
		h.deps.Logger.Error("reorder course failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not reorder course", r)
		return
	}
	h.deps.Audit(r, &tenantID, userID, "courses.reorder", "course", courseID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": courseID, "status": "reordered"})
}

func (h *Handler) handleCreateResource(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := h.requireWriteAccess(w, r)
	if tenantID == "" {
		return
	}
	courseID := r.PathValue("id")
	if !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) || !h.requireDraftCourse(w, r, tenantID, courseID) {
		return
	}
	var req struct {
		Title        string  `json:"title"`
		ResourceType string  `json:"resourceType"`
		URL          string  `json:"url"`
		LessonID     *string `json:"lessonId"`
		FileSize     *int64  `json:"fileSize"`
		MimeType     *string `json:"mimeType"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	fields := map[string]string{}
	if strings.TrimSpace(req.Title) == "" {
		fields["title"] = "Title is required"
	}
	switch req.ResourceType {
	case "file", "link", "embed":
	default:
		fields["resourceType"] = "Invalid resource type"
	}
	if strings.TrimSpace(req.URL) == "" {
		fields["url"] = "URL is required"
	} else if !ValidPublicURL(strings.TrimSpace(req.URL)) {
		fields["url"] = "URL harus http atau https"
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}
	if ok, err := courseExists(r.Context(), h.deps.DB, tenantID, courseID); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create resource", r)
		return
	} else if !ok {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Course not found", r)
		return
	}
	id, err := insertResource(r.Context(), h.deps.DB, tenantID, courseID, req.LessonID,
		strings.TrimSpace(req.Title), req.ResourceType, strings.TrimSpace(req.URL), req.FileSize, req.MimeType)
	if err != nil {
		h.deps.Logger.Error("insert resource failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create resource", r)
		return
	}
	h.deps.Audit(r, &tenantID, userID, "courses.resource_create", "course_resource", id)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (h *Handler) handleDeleteResource(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := h.requireWriteAccess(w, r)
	if tenantID == "" {
		return
	}
	resourceID := r.PathValue("id")
	courseID, found := h.courseIDForResource(w, r, tenantID, resourceID)
	if !found || !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) || !h.requireDraftCourse(w, r, tenantID, courseID) {
		return
	}
	ok, err := deleteByID(r.Context(), h.deps.DB, "course_resources", resourceID, tenantID)
	if err != nil {
		h.deps.Logger.Error("delete resource failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Could not delete resource", r)
		return
	}
	if !ok {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Resource not found", r)
		return
	}
	h.deps.Audit(r, &tenantID, userID, "courses.resource_delete", "course_resource", resourceID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": resourceID, "status": "deleted"})
}
