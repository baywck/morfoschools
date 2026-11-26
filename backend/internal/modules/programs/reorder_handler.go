package programs

import "net/http"

type reorderProgramSection struct {
	ID      string   `json:"id"`
	ItemIDs []string `json:"itemIds"`
}

func (h *Handler) handleReorderProgram(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "programs:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" || !h.deps.RequireCSRF(w, r) {
		return
	}
	programID := r.PathValue("id")
	p, ok := h.requireProgramAccess(w, r, tenantID, programID)
	if !ok || !h.requireDraftProgram(w, r, p) {
		return
	}
	var req struct {
		Sections []reorderProgramSection `json:"sections"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "reorder_failed", "Could not reorder program", r)
		return
	}
	defer tx.Rollback()
	for si, section := range req.Sections {
		res, err := tx.ExecContext(r.Context(), `
			UPDATE program_sections SET sort_order = $1, updated_at = now()
			WHERE id = $2 AND tenant_id = $3 AND program_id = $4`, si, section.ID, tenantID, programID)
		if err != nil {
			h.deps.WriteError(w, http.StatusInternalServerError, "reorder_failed", "Could not reorder program", r)
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			h.deps.WriteError(w, http.StatusNotFound, "not_found", "Program section not found", r)
			return
		}
		for ii, itemID := range section.ItemIDs {
			res, err := tx.ExecContext(r.Context(), `
				UPDATE program_items SET section_id = $1, sort_order = $2, updated_at = now()
				WHERE id = $3 AND tenant_id = $4 AND program_id = $5`, section.ID, ii, itemID, tenantID, programID)
			if err != nil {
				h.deps.WriteError(w, http.StatusInternalServerError, "reorder_failed", "Could not reorder program", r)
				return
			}
			if n, _ := res.RowsAffected(); n == 0 {
				h.deps.WriteError(w, http.StatusNotFound, "not_found", "Program item not found", r)
				return
			}
		}
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "reorder_failed", "Could not reorder program", r)
		return
	}
	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "programs.reorder", "program", programID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": programID, "status": "reordered"})
}
