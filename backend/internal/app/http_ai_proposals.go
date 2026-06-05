package app

import (
	"context"
	"database/sql"
	"encoding/json"
	blueprint "morfoschools/backend/internal/agents/blueprint"
	examagent "morfoschools/backend/internal/agents/exam"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
	subjectsmodule "morfoschools/backend/internal/modules/subjects"
	"morfoschools/backend/internal/platform/ai"
	"net/http"
	"time"
)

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

func (a *App) extractAgentIntent(ctx context.Context, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) (orchestrator.IntentResponse, error) {
	prompt := orchestrator.BuildIntentExtractorPrompt(orchestrator.IntentExtractorPromptInput{
		SubjectsJSON:     a.agentSubjectCatalog(ctx, tenantID),
		ActiveEntities:   req.Shadow.ActiveEntities,
		AgentContextPack: orchestrator.MustJSON(a.buildAgentContextPack(ctx, tenantID, sessionID, req.Shadow.ActiveEntities, req.Message)),
	})
	messages := []ai.Message{{Role: "system", Content: prompt}, {Role: "user", Content: req.Message}}
	provider, providerErr := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, Roles: roles, EffectiveTenantID: &tenantID}, tenantID)
	if providerErr != nil {
		return orchestrator.IntentResponse{}, providerErr
	}
	resp, err := a.callLLMWithProvider(ctx, provider, messages)
	if err != nil {
		return orchestrator.IntentResponse{}, err
	}
	if len(resp.Choices) == 0 {
		return orchestrator.IntentResponse{}, orchestrator.EmptyIntentResponseError()
	}
	content := orchestrator.ExtractJSONObject(resp.Choices[0].Message.Content)
	var out orchestrator.IntentResponse
	if err := orchestrator.DecodeJSONBytes([]byte(content), &out); err != nil {
		return orchestrator.IntentResponse{}, err
	}
	if orchestrator.EmptyJSONArgsNeeded(out.Args) {
		out.Args = orchestrator.EmptyJSONArgs()
	}
	return out, nil
}

func (a *App) agentSubjectCatalog(ctx context.Context, tenantID string) string {
	rows, err := subjectsmodule.ListSubjectNames(ctx, subjectsmodule.NewSQLQueryer(a.db), tenantID, 50)
	if err != nil {
		return orchestrator.EmptySubjectCatalogJSON()
	}
	return orchestrator.SubjectCatalogJSON(rows)
}

func (a *App) tryCreateAgentProposalFromIntent(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID string, req aiChatRequest) bool {
	lower := orchestrator.LowerMessage(req.Message)

	if orchestrator.IsExamDeleteIntent(lower) {
		content := a.askLLMForErrorMessage(r.Context(), tenantID, userID, orchestrator.ExamDeleteDeniedSituation(), orchestrator.ExamDeleteDeniedFallback())
		if content == "" {
			content = orchestrator.ExamDeleteDeniedMessage()
		}
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.AssistantChatResponse(content, sessionID))
		return true
	}
	isBlueprintPage := orchestrator.IsBlueprintPage(req.Shadow.Route, req.Shadow.ActiveEntities)
	if isBlueprintPage && orchestrator.ContainsDeleteWord(lower) {
		content := orchestrator.BlueprintSlotDeleteDeniedMessage()
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.AssistantChatResponse(content, sessionID))
		return true
	}
	if isBlueprintPage && (orchestrator.ClassifyShortReply(lower) == "affirm" || blueprint.IsDraftSaveRequest(lower)) {
		return false
	}
	auth := AuthFromContext(r.Context())
	roles := []string{}
	if auth != nil {
		roles = auth.Roles
	}
	classification, classErr := a.classifyAgentTurn(r.Context(), tenantID, userID, roles, sessionID, req)
	if classErr != nil {
		a.logger.Error("agent turn classification failed", "error", classErr)
		if isBlueprintPage && blueprint.IsExplicitProposalFallbackCommand(lower) {
			return false
		}
		if !orchestrator.IsExamMutationCandidate(lower) {
			return false
		}
	} else if orchestrator.IsPlanRequestMode(classification.Mode) {
		return false
	} else if !orchestrator.IsProposalRequestMode(classification.Mode) {
		return false
	} else if orchestrator.Workflow(classification.Workflow) == "" && isBlueprintPage {
		return false
	} else if orchestrator.Workflow(classification.Workflow) == orchestrator.WorkflowCreateBlueprintSlots {
		return false
	} else if orchestrator.HasClassifierArgs(classification.Args) {
		intent := orchestrator.IntentFromClassification(classification.Workflow, classification.Args)
		return a.createAgentProposalFromIntentResponse(w, r, tenantID, userID, sessionID, req, intent)
	}
	intent, err := a.extractAgentIntent(r.Context(), tenantID, userID, roles, sessionID, req)
	if err != nil {
		if !orchestrator.ShouldFallbackToExamIntent(err, lower) {
			return false
		}
		if fallback, ok := examsmodule.BuildAgentFallbackCreateExamIntent(r.Context(), agentruntime.NewSQLStore(a.db), subjectsmodule.NewSQLQueryer(a.db), examsmodule.AgentFallbackIntentInput{TenantID: tenantID, SessionID: sessionID, UserID: userID, Message: req.Message}); ok {
			intent = orchestrator.FallbackIntentResponse(fallback.Intent, fallback.Workflow, fallback.RawArgs)
		} else {
			return false
		}
	} else if orchestrator.ShouldReplaceDiscussionWithFallback(orchestrator.IntentResponseFromRaw(intent.Intent, intent.Workflow, intent.Args), lower, a.genericAgentCreateExamIntent(intent)) {
		if fallback, ok := examsmodule.BuildAgentFallbackCreateExamIntent(r.Context(), agentruntime.NewSQLStore(a.db), subjectsmodule.NewSQLQueryer(a.db), examsmodule.AgentFallbackIntentInput{TenantID: tenantID, SessionID: sessionID, UserID: userID, Message: req.Message}); ok {
			intent = orchestrator.FallbackIntentResponse(fallback.Intent, fallback.Workflow, fallback.RawArgs)
		}
	}
	return a.createAgentProposalFromIntentResponse(w, r, tenantID, userID, sessionID, req, intent)
}

func (a *App) createAgentProposalFromIntentResponse(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID string, req aiChatRequest, intent orchestrator.IntentResponse) bool {
	workflow := orchestrator.WorkflowFromIntent(intent.Intent, intent.Workflow)
	if !orchestrator.IsExamProposalWorkflow(workflow) {
		return false
	}
	if orchestrator.IntentResponseHasMissingFields(orchestrator.IntentResponseFromMissingFields(intent.MissingFields)) {
		content := a.askLLMForErrorMessage(r.Context(), tenantID, userID, orchestrator.MissingFieldsSituation(), orchestrator.MissingFieldsDetail(intent.MissingFields))
		if content == "" {
			content = orchestrator.MissingFieldsMessage(intent.MissingFields)
		}
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, orchestrator.AssistantChatResponse(content, sessionID))
		return true
	}
	var cleanArgs []byte
	var preview string
	if workflow == orchestrator.WorkflowCreateExam {
		args, err := examagent.DecodeCreateArgs(intent.Args)
		if err != nil {
			return false
		}
		args.ExamType = orchestrator.NormalizeCreateExamType(args.ExamType)
		if fields := a.validateAgentCreateExamArgs(r.Context(), tenantID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = examagent.EncodeCreateArgs(args)
		preview = a.buildAgentCreateExamPreview(args)
	} else if workflow == orchestrator.WorkflowEditExam {
		args, err := examagent.DecodeEditArgs(intent.Args)
		if err != nil {
			return false
		}
		args.ExamID = orchestrator.NormalizeWorkflowEntityID(args.ExamID, orchestrator.ActiveExamEntityID(req.Shadow.ActiveEntities))
		if fields := a.validateAgentEditExamArgs(r.Context(), tenantID, userID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = examagent.EncodeEditArgs(args)
		preview = a.buildAgentEditExamPreview(r.Context(), tenantID, args)
	} else {
		args, err := examagent.DecodeCreateSectionArgs(intent.Args)
		if err != nil {
			return false
		}
		args.ExamID = orchestrator.NormalizeWorkflowEntityID(args.ExamID, orchestrator.ActiveExamEntityID(req.Shadow.ActiveEntities))
		if fields := a.validateAgentCreateExamSectionArgs(r.Context(), tenantID, userID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = examagent.EncodeCreateSectionArgs(args)
		preview = a.buildAgentCreateExamSectionPreview(r.Context(), tenantID, args)
	}
	proposalID, err := a.createAgentProposal(r, tenantID, userID, sessionID, workflow, cleanArgs, preview)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "proposal_failed", "Could not create proposal", r)
		return true
	}
	content := preview
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
	writeJSON(w, http.StatusOK, orchestrator.ProposalCreatedChatResponse(content, sessionID, proposalID, workflow, preview))
	return true
}

func (a *App) genericAgentCreateExamIntent(intent orchestrator.IntentResponse) bool {
	if intent.Intent != string(orchestrator.WorkflowCreateExam) && intent.Workflow != string(orchestrator.WorkflowCreateExam) {
		return false
	}
	args, err := examagent.DecodeGenericCreateArgs(intent.Args)
	if err != nil {
		return false
	}
	return orchestrator.IsGenericCreateExamIntent(intent.Intent, intent.Workflow, args.Title)
}
