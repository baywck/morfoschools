package academic

import "net/http"

func (h *Handler) RegisterTeacherSubjectRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/teachers/{id}/subjects", h.handleListTeacherSubjects)
	mux.HandleFunc("POST /api/v1/teachers/{id}/subjects", h.handleAssignTeacherSubject)
	mux.HandleFunc("DELETE /api/v1/teachers/{id}/subjects/{subjectId}", h.handleUnassignTeacherSubject)
}

func (h *Handler) handleListTeacherSubjects(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	subjects, err := h.teacherSubjectService.ListSubjects(r.Context(), tenantID, r.PathValue("id"))
	if err != nil {
		h.deps.Logger.Error("list teacher subjects failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "lookup_failed", "Could not load subjects", r)
		return
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"data": subjects})
}

func (h *Handler) handleAssignTeacherSubject(w http.ResponseWriter, r *http.Request) {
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

	teacherID := r.PathValue("id")
	var req struct {
		SubjectID string `json:"subjectId"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if err := h.teacherSubjectService.Assign(r.Context(), tenantID, teacherID, req.SubjectID); err != nil {
		if h.writeServiceError(w, r, err, "Teacher not found") {
			return
		}
		h.deps.Logger.Error("assign teacher subject failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "assign_failed", "Could not assign subject", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "teachers.assign_subject", "teacher", teacherID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"teacherId": teacherID, "subjectId": req.SubjectID})
}

func (h *Handler) handleUnassignTeacherSubject(w http.ResponseWriter, r *http.Request) {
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

	teacherID := r.PathValue("id")
	if err := h.teacherSubjectService.Unassign(r.Context(), tenantID, teacherID, r.PathValue("subjectId")); err != nil {
		h.deps.Logger.Error("unassign teacher subject failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "unassign_failed", "Could not unassign subject", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "teachers.unassign_subject", "teacher", teacherID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "unassigned"})
}
