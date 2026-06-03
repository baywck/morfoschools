package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	"net/http"
	"strings"
	"time"

	agentruntime "morfoschools/backend/internal/agents/runtime"
)

type agentProposalPayload struct {
	Workflow orchestrator.Workflow `json:"workflow"`
	Args     json.RawMessage       `json:"args"`
	Preview  string                `json:"preview"`
	Result   *json.RawMessage      `json:"result,omitempty"`
}

func (a *App) createAgentProposal(r *http.Request, tenantID, userID, sessionID string, workflow orchestrator.Workflow, args json.RawMessage, preview string) (string, error) {
	return agentruntime.CreateProposal(r.Context(), a.db, agentruntime.CreateProposalInput{TenantID: tenantID, UserID: userID, SessionID: sessionID, Workflow: string(workflow), Args: args, Preview: preview})
}

func (a *App) handleAgentConfirm(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req struct {
		ProposalID string `json:"proposalId"`
	}
	if err := readJSON(r, &req); err != nil || req.ProposalID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "proposalId is required", r)
		return
	}
	proposal, err := agentruntime.LoadProposalForUser(r.Context(), a.db, req.ProposalID, auth.UserID)
	if err == sql.ErrNoRows {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Proposal not found", r)
		return
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load proposal", r)
		return
	}
	if proposal.Status != "pending" {
		writeErrorJSON(w, http.StatusConflict, "already_processed", "This proposal has already been processed", r)
		return
	}
	if time.Now().After(proposal.ExpiresAt) {
		_ = agentruntime.MarkExpired(r.Context(), a.db, req.ProposalID)
		writeErrorJSON(w, http.StatusGone, "expired", "This proposal has expired", r)
		return
	}
	result, err := a.executeAgentWorkflow(r.Context(), proposal.TenantID, auth.UserID, orchestrator.Workflow(proposal.Workflow), proposal.Args)
	if err != nil {
		b, _ := json.Marshal(map[string]any{"error": err.Error()})
		_ = agentruntime.MarkFailed(r.Context(), a.db, req.ProposalID, err.Error(), b)
		writeErrorJSON(w, http.StatusInternalServerError, "execution_failed", "Could not execute proposal", r)
		return
	}
	resultJSON, _ := json.Marshal(result)
	_ = agentruntime.MarkConfirmed(r.Context(), a.db, req.ProposalID, resultJSON)
	writeJSON(w, http.StatusOK, map[string]any{"result": result})
}

func (a *App) tryConfirmLatestAgentProposalFromChat(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID, message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	confirmWords := map[string]bool{"ya": true, "iya": true, "ok": true, "oke": true, "simpan": true, "confirm": true, "konfirmasi": true, "lanjut": true, "save": true}
	matched := confirmWords[lower]
	if !matched && (strings.Contains(lower, "buat") || strings.Contains(lower, "bikin") || strings.Contains(lower, "create")) && (strings.Contains(lower, "ujiannya") || strings.Contains(lower, "examnya") || strings.Contains(lower, "ujianya") || strings.Contains(lower, "exam")) {
		matched = true
	}
	if !matched {
		return false
	}
	proposal, err := agentruntime.LoadLatestPendingProposal(r.Context(), a.db, tenantID, userID, sessionID)
	if err == sql.ErrNoRows {
		return false
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load pending proposal", r)
		return true
	}
	if time.Now().After(proposal.ExpiresAt) {
		_ = agentruntime.MarkExpired(r.Context(), a.db, proposal.ID)
		writeErrorJSON(w, http.StatusGone, "expired", "This proposal has expired", r)
		return true
	}
	if fields := a.validateAgentProposalBeforeConfirm(r.Context(), tenantID, userID, orchestrator.Workflow(proposal.Workflow), proposal.Args); len(fields) > 0 {
		content := a.buildAgentProposalValidationMessageWithLLM(r.Context(), tenantID, userID, fields)
		b, _ := json.Marshal(map[string]any{"fields": fields})
		_ = agentruntime.MarkFailed(r.Context(), a.db, proposal.ID, "validation failed", b)
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, "assistant", content, 0)
		writeJSON(w, http.StatusOK, map[string]any{"message": map[string]string{"role": "assistant", "content": content}, "sessionId": sessionID, "tokens": 0, "mutated": false, "validation": fields})
		return true
	}
	result, err := a.executeAgentWorkflow(r.Context(), tenantID, userID, orchestrator.Workflow(proposal.Workflow), proposal.Args)
	if err != nil {
		b, _ := json.Marshal(map[string]any{"error": err.Error()})
		_ = agentruntime.MarkFailed(r.Context(), a.db, proposal.ID, err.Error(), b)
		writeErrorJSON(w, http.StatusInternalServerError, "execution_failed", "Could not execute proposal", r)
		return true
	}
	resultJSON, _ := json.Marshal(result)
	_ = agentruntime.MarkConfirmed(r.Context(), a.db, proposal.ID, resultJSON)
	content := summarizeAgentProposalResult(result)
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, "assistant", content, 0)
	writeJSON(w, http.StatusOK, map[string]any{"message": map[string]string{"role": "assistant", "content": content}, "sessionId": sessionID, "tokens": 0, "mutated": true, "result": result})
	return true
}

// summarizeAgentProposalResult builds an honest confirmation message based on
// the concrete counts the workflow returned, so the chat can never claim a
// generic success when nothing was actually written.
func summarizeAgentProposalResult(result orchestrator.WorkflowResult) string {
	switch result.Workflow {
	case orchestrator.WorkflowCreateBlueprintSlots:
		n := intFromAny(result.Data["createdSlots"])
		if n <= 0 {
			return "⚠️ Tidak ada slot kisi-kisi yang dibuat. Proposal tidak berisi slot valid."
		}
		return fmt.Sprintf("✅ %d slot kisi-kisi berhasil dibuat.", n)
	case orchestrator.WorkflowEditBlueprintSlot:
		return "✅ Slot kisi-kisi berhasil diperbarui."
	case orchestrator.WorkflowEditBlueprintSlots:
		n := intFromAny(result.Data["updatedSlots"])
		if n <= 0 {
			return "⚠️ Tidak ada slot yang diperbarui."
		}
		return fmt.Sprintf("✅ %d slot kisi-kisi berhasil diperbarui.", n)
	case orchestrator.WorkflowCreateExam:
		content := "✅ Exam berhasil dibuat."
		if examID, ok := result.Data["examId"].(string); ok && examID != "" {
			content += "\n\nExam ID: " + examID
		}
		return content
	case orchestrator.WorkflowCreateExamSection:
		return "✅ Bagian/section exam berhasil dibuat."
	case orchestrator.WorkflowEditExam:
		return "✅ Detail exam berhasil diperbarui."
	}
	content := "✅ Proposal dikonfirmasi dan berhasil disimpan."
	if examID, ok := result.Data["examId"].(string); ok && examID != "" {
		content += "\n\nExam ID: " + examID
	}
	return content
}

func intFromAny(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func (a *App) handleAgentCancel(w http.ResponseWriter, r *http.Request) {
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	var req struct {
		ProposalID string `json:"proposalId"`
	}
	if err := readJSON(r, &req); err != nil || req.ProposalID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "proposalId is required", r)
		return
	}
	_ = agentruntime.CancelPendingForUser(r.Context(), a.db, req.ProposalID, auth.UserID)
	writeJSON(w, http.StatusOK, map[string]any{"status": "cancelled"})
}
