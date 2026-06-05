package exams

import "net/http"

// Stimuli — text-only library entries that can be attached to exam
// question groups (typically AKM literasi/numerasi). Per ADR-0010.
//
// Lifecycle:
//   exam_scoped — created inline in question form, only visible inside
//                 its parent exam. Default for inline-created stimuli
//                 to avoid library pollution.
//   shared      — promoted to library, visible across the tenant.
//   archived    — hidden from new selections but kept for audit and
//                 to preserve the snapshots in exams that already use it.
//
// Permission model:
//   - Anyone with exams:write can read SHARED stimuli to attach them.
//   - exam_scoped stimuli are visible only when fetched in the context
//     of their parent exam (UI must filter by parent_exam_id).
//   - Only the owner OR a tenant admin can edit/archive a stimulus.
//
// We treat stimuli as creator-owned for delete purposes (no
// collaborator junction table for stimuli — too granular, and the
// snapshot semantics protect exams from rogue edits anyway).

func (h *Handler) RegisterStimuliRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/stimuli", h.handleListStimuli)
	mux.HandleFunc("POST /api/v1/stimuli", h.handleCreateStimulus)
	mux.HandleFunc("GET /api/v1/stimuli/{id}", h.handleGetStimulus)
	mux.HandleFunc("PATCH /api/v1/stimuli/{id}", h.handleUpdateStimulus)
	mux.HandleFunc("PATCH /api/v1/stimuli/{id}/archive", h.handleArchiveStimulus)
	mux.HandleFunc("PATCH /api/v1/stimuli/{id}/promote", h.handlePromoteStimulus)
	mux.HandleFunc("POST /api/v1/stimuli/{id}/sync-snapshot", h.handleSyncStimulusSnapshot)
}

type stimulusRow struct {
	ID           string  `json:"id"`
	OwnerUserID  string  `json:"ownerUserId"`
	OwnerName    string  `json:"ownerName"`
	Type         string  `json:"type"`
	Title        string  `json:"title"`
	Content      string  `json:"content"`
	Source       *string `json:"source,omitempty"`
	Lifecycle    string  `json:"lifecycle"`
	ParentExamID *string `json:"parentExamId,omitempty"`
	UsageCount   int     `json:"usageCount"`
	CreatedAt    string  `json:"createdAt"`
	UpdatedAt    string  `json:"updatedAt"`
}
