package app

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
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
		b := orchestrator.ProposalExecutionErrorJSON(err)
		_ = agentruntime.MarkFailed(r.Context(), a.db, req.ProposalID, err.Error(), b)
		writeErrorJSON(w, http.StatusInternalServerError, "execution_failed", "Could not execute proposal", r)
		return
	}
	resultJSON := orchestrator.ProposalResultJSON(result)
	_ = agentruntime.MarkConfirmed(r.Context(), a.db, req.ProposalID, resultJSON)
	writeJSON(w, http.StatusOK, map[string]any{"result": result})
}

func (a *App) tryConfirmLatestAgentProposalFromChat(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID, message string) bool {
	if !orchestrator.IsProposalConfirmationMessage(message) {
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
	if fields := a.pendingBlueprintCreateSlotsProposalFields(r, tenantID, userID, orchestrator.Workflow(proposal.Workflow), proposal.Args); orchestrator.HasProposalValidationFields(fields) {
		content := a.blueprintProposalValidationContent(r, tenantID, userID, fields)
		b := orchestrator.ProposalValidationJSON(fields)
		_ = agentruntime.MarkFailed(r.Context(), a.db, proposal.ID, orchestrator.ProposalValidationFailedReason(), b)
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, "assistant", content, 0)
		writeJSON(w, http.StatusOK, map[string]any{"message": map[string]string{"role": "assistant", "content": content}, "sessionId": sessionID, "tokens": 0, "mutated": false, "validation": fields})
		return true
	}
	result, err := a.executeAgentWorkflow(r.Context(), tenantID, userID, orchestrator.Workflow(proposal.Workflow), proposal.Args)
	if err != nil {
		b := orchestrator.ProposalExecutionErrorJSON(err)
		_ = agentruntime.MarkFailed(r.Context(), a.db, proposal.ID, err.Error(), b)
		writeErrorJSON(w, http.StatusInternalServerError, "execution_failed", "Could not execute proposal", r)
		return true
	}
	resultJSON := orchestrator.ProposalResultJSON(result)
	_ = agentruntime.MarkConfirmed(r.Context(), a.db, proposal.ID, resultJSON)
	content := orchestrator.SummarizeProposalResult(result)
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, "assistant", content, 0)
	writeJSON(w, http.StatusOK, map[string]any{"message": map[string]string{"role": "assistant", "content": content}, "sessionId": sessionID, "tokens": 0, "mutated": true, "result": result})
	return true
}

func (a *App) pendingBlueprintCreateSlotsProposalFields(r *http.Request, tenantID, userID string, workflow orchestrator.Workflow, raw json.RawMessage) map[string]string {
	if !orchestrator.ShouldValidateCreateBlueprintSlotsProposal(workflow) {
		return nil
	}
	var args agentCreateBlueprintSlotsArgs
	if err := orchestrator.DecodeJSONBytes(raw, &args); err != nil {
		return orchestrator.UnreadableProposalFields()
	}
	return a.blueprintAgentWorkflowService().ValidateCreateBlueprintSlots(r.Context(), tenantID, userID, toBlueprintModuleCreateSlotsArgs(args))
}

func (a *App) blueprintProposalValidationContent(r *http.Request, tenantID, userID string, fields map[string]string) string {
	msg := a.askLLMForMessage(r.Context(), tenantID, userID, orchestrator.ProposalValidationPrompt(), orchestrator.ProposalValidationUserContext(fields))
	return orchestrator.ProposalValidationMessageOrFallback(msg, fields)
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
