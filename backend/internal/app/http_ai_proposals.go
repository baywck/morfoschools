package app

import "net/http"

func (a *App) handleAIConfirm(w http.ResponseWriter, r *http.Request) {
	writeErrorJSON(w, http.StatusServiceUnavailable, "ai_reset", "AI proposal confirmation is temporarily disabled", r)
}

func (a *App) handleAICancel(w http.ResponseWriter, r *http.Request) {
	writeErrorJSON(w, http.StatusServiceUnavailable, "ai_reset", "AI proposal cancellation is temporarily disabled", r)
}
