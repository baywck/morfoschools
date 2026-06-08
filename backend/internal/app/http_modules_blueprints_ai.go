package app

import "net/http"

func (a *App) registerBlueprintSlotAIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/exam-blueprint-slots/{slotId}/ai-edit", a.handleAIEditExamBlueprintSlot)
}

func (a *App) handleAIEditExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	writeErrorJSON(w, http.StatusServiceUnavailable, "ai_agents_reset", "AI agents have been reset and slot AI edit is temporarily disabled", r)
}
