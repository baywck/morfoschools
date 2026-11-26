package programs

import (
	"database/sql"
	"net/http"
)

type ProgramAccess struct {
	ID          string
	OwnerUserID string
	Status      string
}

// requireProgramAccess is the single owner/admin gate for a program. It
// returns 404 instead of 403 so another teacher cannot probe program IDs.
func (h *Handler) requireProgramAccess(w http.ResponseWriter, r *http.Request, tenantID, programID string) (ProgramAccess, bool) {
	var p ProgramAccess
	err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT id, owner_user_id, status
		FROM programs WHERE id = $1 AND tenant_id = $2`,
		programID, tenantID,
	).Scan(&p.ID, &p.OwnerUserID, &p.Status)
	if err == sql.ErrNoRows {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Program not found", r)
		return ProgramAccess{}, false
	}
	if err != nil {
		h.deps.Logger.Error("program access lookup failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "access_lookup_failed", "Could not verify program access", r)
		return ProgramAccess{}, false
	}
	auth := h.deps.AuthFromContext(r)
	if p.OwnerUserID != auth.UserID && !auth.ProgramAdmin {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Program not found", r)
		return ProgramAccess{}, false
	}
	return p, true
}

func (h *Handler) requireSectionAccess(w http.ResponseWriter, r *http.Request, tenantID, sectionID string) (ProgramAccess, bool) {
	var programID string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT program_id FROM program_sections WHERE id = $1 AND tenant_id = $2`,
		sectionID, tenantID,
	).Scan(&programID); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Program section not found", r)
		return ProgramAccess{}, false
	}
	return h.requireProgramAccess(w, r, tenantID, programID)
}

func (h *Handler) requireItemAccess(w http.ResponseWriter, r *http.Request, tenantID, itemID string) (ProgramAccess, bool) {
	var programID string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT program_id FROM program_items WHERE id = $1 AND tenant_id = $2`,
		itemID, tenantID,
	).Scan(&programID); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Program item not found", r)
		return ProgramAccess{}, false
	}
	return h.requireProgramAccess(w, r, tenantID, programID)
}

func (h *Handler) requireDraftProgram(w http.ResponseWriter, r *http.Request, p ProgramAccess) bool {
	if p.Status != "draft" {
		h.deps.WriteError(w, http.StatusConflict, "invalid_state", "Published or archived program structure is locked", r)
		return false
	}
	return true
}
