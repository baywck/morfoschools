package courses

import (
	"net/http"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
	"morfoschools/backend/internal/platform/storage"
)

const (
	maxDocumentUploadBytes   = 50 << 20 // 50MB
	maxSubmissionUploadBytes = 20 << 20 // 20MB
)

// handleUploadCourseFile stores a course material on R2 and returns its
// public URL. No DB write here — the client then PATCHes the lesson or
// creates a resource with the returned URL.
func (h *Handler) handleUploadCourseFile(w http.ResponseWriter, r *http.Request) {
	tenantID, userID := h.requireWriteAccess(w, r)
	if tenantID == "" {
		return
	}
	if h.deps.UploadObject == nil {
		h.deps.WriteError(w, http.StatusServiceUnavailable, "storage_unavailable", "File storage is not configured", r)
		return
	}
	courseID := r.PathValue("id")
	if !h.requireCourse(w, r, courseID, collabdomain.ActionWrite) || !h.requireDraftCourse(w, r, tenantID, courseID) {
		return
	}
	if ok, err := courseExists(r.Context(), h.deps.DB, tenantID, courseID); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "upload_failed", "Could not upload file", r)
		return
	} else if !ok {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Course not found", r)
		return
	}

	// Teacher video uploads are intentionally disabled for now; use a
	// YouTube/video URL. Documents remain small enough to proxy safely.
	kind := r.URL.Query().Get("kind")
	if kind == "video" {
		h.deps.WriteValidation(w, map[string]string{"kind": "Video upload is disabled; use a YouTube or video URL"}, r)
		return
	}
	if kind != "document" {
		h.deps.WriteValidation(w, map[string]string{"kind": "kind must be document"}, r)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxDocumentUploadBytes)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		h.deps.WriteError(w, http.StatusRequestEntityTooLarge, "file_too_large", "File exceeds the size limit", r)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		h.deps.WriteValidation(w, map[string]string{"file": "File is required"}, r)
		return
	}
	defer file.Close()

	contentType := header.Header.Get("Content-Type")
	if !storage.AllowedDocumentContentType(contentType) {
		h.deps.WriteValidation(w, map[string]string{"file": "File type is not allowed for " + kind}, r)
		return
	}

	url, err := h.deps.UploadObject(r.Context(),
		storage.CourseObjectKey(courseID, header.Filename),
		contentType, "public, max-age=31536000, immutable", file)
	if err != nil {
		h.deps.Logger.Error("course upload failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "upload_failed", "Could not upload file", r)
		return
	}

	h.deps.Audit(r, &tenantID, userID, "courses.upload", "course", courseID)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{
		"url":      url,
		"fileName": header.Filename,
		"fileSize": header.Size,
		"mimeType": contentType,
	})
}
