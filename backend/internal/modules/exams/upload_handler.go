package exams

import (
	"net/http"

	"morfoschools/backend/internal/platform/storage"
)

const maxExamImageUploadBytes = 5 << 20 // 5MB

// HandleUploadImage stores question/stimulus editor images on R2.
func (h *Handler) HandleUploadImage(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:write") || !h.deps.RequireCSRF(w, r) {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	examID := r.PathValue("id")
	if !h.deps.RequireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if h.deps.UploadObject == nil {
		h.deps.WriteError(w, http.StatusServiceUnavailable, "storage_unavailable", "File storage is not configured", r)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxExamImageUploadBytes)
	if err := r.ParseMultipartForm(maxExamImageUploadBytes); err != nil {
		h.deps.WriteError(w, http.StatusRequestEntityTooLarge, "file_too_large", "Image exceeds the 5MB limit", r)
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		h.deps.WriteValidation(w, map[string]string{"file": "Image is required"}, r)
		return
	}
	defer file.Close()

	contentType := header.Header.Get("Content-Type")
	if !storage.AllowedImageContentType(contentType) {
		h.deps.WriteValidation(w, map[string]string{"file": "Use PNG, JPG, WEBP, or GIF"}, r)
		return
	}
	url, err := h.deps.UploadObject(r.Context(), storage.ExamImageObjectKey(examID, header.Filename), contentType, "public, max-age=31536000, immutable", file)
	if err != nil {
		h.deps.Logger.Error("exam image upload failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "upload_failed", "Could not upload image", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "exams.image_upload", "exam", examID)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"url": url})
}
