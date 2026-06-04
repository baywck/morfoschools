package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
)

type agentProposalPayload = orchestrator.ProposalPayload

type agentExamWorkflowExecutor struct {
	app *App
}

func (e agentExamWorkflowExecutor) ExecuteAgentCreateExam(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentCreateExam(ctx, tenantID, userID, args)
}

func (e agentExamWorkflowExecutor) ExecuteAgentEditExam(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentEditExam(ctx, tenantID, userID, args)
}

func (e agentExamWorkflowExecutor) ExecuteAgentCreateExamSection(ctx context.Context, tenantID, userID string, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	return e.app.executeAgentCreateExamSection(ctx, tenantID, userID, args)
}

func (a *App) executeAgentWorkflow(ctx context.Context, tenantID, userID string, workflow orchestrator.Workflow, args json.RawMessage) (orchestrator.WorkflowResult, error) {
	switch workflow {
	case orchestrator.WorkflowCreateExam, orchestrator.WorkflowEditExam, orchestrator.WorkflowCreateExamSection:
		result, handled, err := examsmodule.ExecuteAgentWorkflow(ctx, agentExamWorkflowExecutor{app: a}, tenantID, userID, workflow, args)
		if handled || err != nil {
			return result, err
		}
	case orchestrator.WorkflowCreateBlueprintSlots, orchestrator.WorkflowEditBlueprintSlot, orchestrator.WorkflowEditBlueprintSlots:
		result, handled, err := blueprintsmodule.ExecuteAgentWorkflow(ctx, a.blueprintAgentWorkflowService(), tenantID, userID, workflow, args)
		if handled || err != nil {
			return result, err
		}
	default:
		return orchestrator.WorkflowResult{}, orchestrator.UnsupportedWorkflowError(workflow)
	}
	return orchestrator.WorkflowResult{}, orchestrator.UnsupportedWorkflowError(workflow)
}

func (a *App) createAgentProposal(r *http.Request, tenantID, userID, sessionID string, workflow orchestrator.Workflow, args json.RawMessage, preview string) (string, error) {
	return agentruntime.CreateProposal(r.Context(), agentruntime.NewSQLStore(a.db), agentruntime.CreateProposalInput{TenantID: tenantID, UserID: userID, SessionID: sessionID, Workflow: string(workflow), Args: args, Preview: preview})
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
	proposal, err := agentruntime.LoadProposalForUser(r.Context(), agentruntime.NewSQLStore(a.db), req.ProposalID, auth.UserID)
	if err == sql.ErrNoRows {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Proposal not found", r)
		return
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load proposal", r)
		return
	}
	if !orchestrator.ProposalIsPending(proposal.Status) {
		writeErrorJSON(w, http.StatusConflict, "already_processed", "This proposal has already been processed", r)
		return
	}
	if orchestrator.ProposalExpired(time.Now(), proposal.ExpiresAt) {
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
	writeJSON(w, http.StatusOK, orchestrator.ProposalConfirmResult(result))
}

func (a *App) tryConfirmLatestAgentProposalFromChat(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID, message string) bool {
	if !orchestrator.IsProposalConfirmationMessage(message) {
		return false
	}
	proposal, err := agentruntime.LoadLatestPendingProposal(r.Context(), agentruntime.NewSQLStore(a.db), tenantID, userID, sessionID)
	if err == sql.ErrNoRows {
		return false
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed", "Could not load pending proposal", r)
		return true
	}
	if orchestrator.ProposalExpired(time.Now(), proposal.ExpiresAt) {
		_ = agentruntime.MarkExpired(r.Context(), a.db, proposal.ID)
		writeErrorJSON(w, http.StatusGone, "expired", "This proposal has expired", r)
		return true
	}
	if fields := a.pendingBlueprintCreateSlotsProposalFields(r, tenantID, userID, orchestrator.Workflow(proposal.Workflow), proposal.Args); orchestrator.HasProposalValidationFields(fields) {
		content := a.blueprintProposalValidationContent(r, tenantID, userID, fields)
		b := orchestrator.ProposalValidationJSON(fields)
		_ = agentruntime.MarkFailed(r.Context(), a.db, proposal.ID, orchestrator.ProposalValidationFailedReason(), b)
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.ProposalValidationChatResponse(content, sessionID, fields))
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
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
	writeJSON(w, http.StatusOK, orchestrator.ConfirmedProposalChatResponse(content, sessionID, result))
	return true
}

func (a *App) pendingBlueprintCreateSlotsProposalFields(r *http.Request, tenantID, userID string, workflow orchestrator.Workflow, raw json.RawMessage) map[string]string {
	return orchestrator.ValidatePendingProposalFields(workflow, raw, func(raw []byte) map[string]string {
		return a.blueprintAgentWorkflowService().ValidateCreateBlueprintSlotsRaw(r.Context(), tenantID, userID, raw)
	})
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
	writeJSON(w, http.StatusOK, orchestrator.ProposalCancelResult())
}
