package exams

import (
	"net/http"
	"strings"
)

// HandleListProctors returns the duty roster plus the classes that can
// actually reach this exam, so the UI can render both sides in one round-trip.
func (h *Handler) HandleListProctors(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	examID := r.PathValue("id")
	if !h.deps.RequireExamAccess(w, r, examID, ActionRead) {
		return
	}

	proctors, err := listProctors(r.Context(), h.deps.DB, tenantID, examID)
	if err != nil {
		h.deps.Logger.Error("list proctors failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "proctors_lookup_failed", "Tidak bisa memuat daftar pengawas", r)
		return
	}
	classes, err := listExamClasses(r.Context(), h.deps.DB, tenantID, examID)
	if err != nil {
		h.deps.Logger.Error("list exam classes failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "proctors_lookup_failed", "Tidak bisa memuat daftar kelas", r)
		return
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"proctors": proctors, "classes": classes})
}

// HandleAssignProctor gives a teacher proctor duty over one class, or over
// every class when classSectionId is omitted.
func (h *Handler) HandleAssignProctor(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	examID := r.PathValue("id")
	if !h.deps.RequireExamAccess(w, r, examID, ActionWrite) {
		return
	}

	var req struct {
		TeacherID      string `json:"teacherId"`
		ClassSectionID string `json:"classSectionId"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	req.TeacherID = strings.TrimSpace(req.TeacherID)
	req.ClassSectionID = strings.TrimSpace(req.ClassSectionID)
	if req.TeacherID == "" {
		h.deps.WriteValidation(w, map[string]string{"teacherId": "Pilih guru pengawas"}, r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	var id string
	// ON CONFLICT DO NOTHING over the two partial unique indexes makes a
	// repeated assignment a no-op instead of an error; RETURNING then yields
	// no row, which we report as "already assigned".
	err := h.deps.DB.QueryRowContext(r.Context(), `
		INSERT INTO exam_proctors (tenant_id, exam_id, class_section_id, teacher_id, assigned_by)
		SELECT $1, $2, NULLIF($3,'')::uuid, t.id, $5
		  FROM teachers t
		 WHERE t.id = $4 AND t.tenant_id = $1 AND t.status = 'active'
		ON CONFLICT DO NOTHING
		RETURNING id`,
		tenantID, examID, req.ClassSectionID, req.TeacherID, auth.UserID,
	).Scan(&id)
	if err != nil {
		// No row can mean either "already assigned" or "teacher not found";
		// distinguish so the teacher picker can report the real problem.
		var teacherExists bool
		_ = h.deps.DB.QueryRowContext(r.Context(),
			`SELECT EXISTS(SELECT 1 FROM teachers WHERE id = $1 AND tenant_id = $2 AND status = 'active')`,
			req.TeacherID, tenantID).Scan(&teacherExists)
		if !teacherExists {
			h.deps.WriteValidation(w, map[string]string{"teacherId": "Guru tidak ditemukan atau tidak aktif"}, r)
			return
		}
		h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "already_assigned"})
		return
	}

	h.deps.Audit(r, &tenantID, auth.UserID, "exams.proctor.assign", "exam", examID)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "status": "assigned"})
}

func (h *Handler) HandleRemoveProctor(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	proctorID := r.PathValue("proctorId")

	// Resolve the parent exam first so the same write gate as assignment applies.
	var examID string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT exam_id::text FROM exam_proctors WHERE id = $1 AND tenant_id = $2`,
		proctorID, tenantID).Scan(&examID); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Penugasan pengawas tidak ditemukan", r)
		return
	}
	if !h.deps.RequireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if _, err := h.deps.DB.ExecContext(r.Context(),
		`DELETE FROM exam_proctors WHERE id = $1 AND tenant_id = $2`, proctorID, tenantID); err != nil {
		h.deps.Logger.Error("remove proctor failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "delete_failed", "Tidak bisa menghapus pengawas", r)
		return
	}
	h.deps.Audit(r, &tenantID, h.deps.AuthFromContext(r).UserID, "exams.proctor.remove", "exam", examID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "removed"})
}
