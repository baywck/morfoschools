package programs

import (
	"database/sql"
	"net/http"
)

type ProgramDetail struct {
	ProgramRow
	OwnerUserID  string  `json:"ownerUserId"`
	SubjectID    *string `json:"subjectId"`
	SectionCount int     `json:"sectionCount"`
	ItemCount    int     `json:"itemCount"`
}

func (h *Handler) handleGetProgram(w http.ResponseWriter, r *http.Request) {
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

	var p ProgramDetail
	err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT p.id, p.title, p.description, p.kind, p.status, p.grade_level,
		       p.published_at::text, p.created_at::text, p.owner_user_id,
		       p.subject_id,
		       (SELECT COUNT(*) FROM program_sections s WHERE s.program_id = p.id),
		       (SELECT COUNT(*) FROM program_items i WHERE i.program_id = p.id)
		FROM programs p
		WHERE p.id = $1 AND p.tenant_id = $2`, programID, tenantID,
	).Scan(&p.ID, &p.Title, &p.Description, &p.Kind, &p.Status, &p.GradeLevel,
		&p.PublishedAt, &p.CreatedAt, &p.OwnerUserID, &p.SubjectID, &p.SectionCount, &p.ItemCount)
	if err == sql.ErrNoRows {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Program not found", r)
		return
	}
	if err != nil {
		h.deps.Logger.Error("get program failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "program_lookup_failed", "Could not load program", r)
		return
	}
	h.deps.WriteJSON(w, http.StatusOK, p)
}

// validateProgramForPublish verifies the curriculum is usable before the
// program becomes enrollable.
//
// Draft courses/exams elsewhere in the program are ALLOWED: a semester-long
// program is published once and filled in as it runs, so requiring every item
// to be ready up front would block that entirely. Students simply do not see
// draft items (the reachable* gates require the content to be published), and
// draft items are excluded from sequential unlock and completion via
// ItemIsLiveCondition so they can neither deadlock a section nor hold an
// enrollment open.
//
// What is still required is one section that is completely ready, so a newly
// published program always has something a student can actually start on.
func validateProgramForPublish(db *sql.DB, tenantID, programID string) map[string]string {
	fields := map[string]string{}
	var sections, items, requiredItems, readySections int
	if err := db.QueryRow(`
		SELECT
		  (SELECT COUNT(*) FROM program_sections WHERE tenant_id = $1 AND program_id = $2),
		  (SELECT COUNT(*) FROM program_items WHERE tenant_id = $1 AND program_id = $2),
		  (SELECT COUNT(*) FROM program_items WHERE tenant_id = $1 AND program_id = $2 AND is_required),
		  (SELECT COUNT(*)
		     FROM program_sections s
		    WHERE s.tenant_id = $1 AND s.program_id = $2
		      AND EXISTS (SELECT 1 FROM program_items pi
		                   WHERE pi.section_id = s.id AND pi.tenant_id = $1)
		      AND NOT EXISTS (SELECT 1 FROM program_items pi
		                       WHERE pi.section_id = s.id AND pi.tenant_id = $1
		                         AND NOT `+ItemIsLiveCondition+`))`,
		tenantID, programID,
	).Scan(&sections, &items, &requiredItems, &readySections); err != nil {
		fields["program"] = "Could not validate program contents"
		return fields
	}
	if sections == 0 {
		fields["sections"] = "Tambahkan minimal satu section"
	}
	if items == 0 {
		fields["items"] = "Tambahkan minimal satu course atau exam"
	} else if requiredItems == 0 {
		// Completion is defined by required items; all-optional would mark
		// every enrollment complete the moment it is recomputed.
		fields["items"] = "Minimal satu item harus wajib (required)"
	} else if readySections == 0 {
		fields["items"] = "Minimal satu section harus terisi dan seluruh course/exam di dalamnya sudah dipublish"
	}
	return fields
}

func validateProgramItemReference(db *sql.DB, tenantID, itemType, itemID, programID string) map[string]string {
	fields := map[string]string{}
	var status string
	table := "courses"
	if itemType == "exam" {
		table = "exams"
	}
	if err := db.QueryRow("SELECT status FROM "+table+" WHERE id = $1 AND tenant_id = $2", itemID, tenantID).Scan(&status); err != nil {
		fields["itemId"] = "Course atau exam tidak ditemukan"
		return fields
	}
	if status == "archived" {
		fields["itemId"] = "Course atau exam yang diarsipkan tidak dapat ditambahkan"
	}
	var duplicate bool
	_ = db.QueryRow(`SELECT EXISTS(
		SELECT 1 FROM program_items WHERE tenant_id = $1 AND program_id = $2 AND item_type = $3 AND item_id = $4
	)`, tenantID, programID, itemType, itemID).Scan(&duplicate)
	if duplicate {
		fields["itemId"] = "Item ini sudah ada di program"
	}
	return fields
}
