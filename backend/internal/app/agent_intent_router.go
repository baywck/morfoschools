package app

import (
	"encoding/json"
	"fmt"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	"net/http"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	examsmodule "morfoschools/backend/internal/modules/exams"
)

type agentIntentResponse struct {
	Intent        string          `json:"intent"`
	Workflow      string          `json:"workflow,omitempty"`
	Args          json.RawMessage `json:"args"`
	MissingFields []string        `json:"missingFields"`
}

func (a *App) tryCreateAgentProposalFromIntent(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID string, req aiChatRequest) bool {
	lower := orchestrator.LowerMessage(req.Message)

	if orchestrator.IsExamDeleteIntent(lower) {
		content := a.askLLMForErrorMessage(r.Context(), tenantID, userID, "User ingin menghapus ujian melalui chat", "AI tidak memiliki izin untuk menghapus ujian. Penghapusan harus dilakukan langsung oleh user dari halaman Exams.")
		if content == "" {
			content = "Saya tidak bisa menghapus ujian lewat chat. Silakan hapus langsung dari halaman Exams."
		}
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, map[string]any{"message": map[string]string{"role": "assistant", "content": content}, "sessionId": sessionID, "tokens": 0})
		return true
	}
	isBlueprintPage := orchestrator.IsBlueprintPage(req.Shadow.Route, req.Shadow.ActiveEntities)
	if isBlueprintPage && orchestrator.ContainsDeleteWord(lower) {
		content := "Saya tidak bisa menghapus slot kisi-kisi lewat chat. Untuk duplikasi, hapus slot langsung dari UI atau minta saya membuat proposal edit agar slot duplikat diganti menjadi konten baru."
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, map[string]any{"message": map[string]string{"role": "assistant", "content": content}, "sessionId": sessionID, "tokens": 0})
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
	} else if classification.Mode == "plan_request" {
		return false
	} else if classification.Mode != "proposal_request" {
		return false
	} else if orchestrator.Workflow(classification.Workflow) == "" && isBlueprintPage {
		return false
	} else if orchestrator.Workflow(classification.Workflow) == orchestrator.WorkflowCreateBlueprintSlots {
		return false
	} else if classification.Args != nil && string(classification.Args) != "{}" {
		intent := agentIntentResponseFromOrchestrator(orchestrator.IntentResponseFromRaw(classification.Workflow, classification.Workflow, classification.Args))
		return a.createAgentProposalFromIntentResponse(w, r, tenantID, userID, sessionID, req, intent)
	}
	intent, err := a.extractAgentIntent(r.Context(), tenantID, userID, roles, sessionID, req)
	if err != nil {
		if fallback, ok := examsmodule.BuildAgentFallbackCreateExamIntent(r.Context(), a.db, a.db, examsmodule.AgentFallbackIntentInput{TenantID: tenantID, SessionID: sessionID, Message: req.Message}); ok {
			intent = agentIntentResponseFromOrchestrator(orchestrator.FallbackIntentResponse(fallback.Intent, fallback.Workflow, fallback.RawArgs))
		} else {
			return false
		}
	} else if (orchestrator.IsDiscussionIntent(intent.Intent) || a.genericAgentCreateExamIntent(intent)) && orchestrator.ContainsCreateWord(lower) {
		if fallback, ok := examsmodule.BuildAgentFallbackCreateExamIntent(r.Context(), a.db, a.db, examsmodule.AgentFallbackIntentInput{TenantID: tenantID, SessionID: sessionID, Message: req.Message}); ok {
			intent = agentIntentResponseFromOrchestrator(orchestrator.FallbackIntentResponse(fallback.Intent, fallback.Workflow, fallback.RawArgs))
		}
	}
	return a.createAgentProposalFromIntentResponse(w, r, tenantID, userID, sessionID, req, intent)
}

func agentIntentResponseFromOrchestrator(intent orchestrator.IntentResponse) agentIntentResponse {
	return agentIntentResponse{Intent: intent.Intent, Workflow: intent.Workflow, Args: intent.Args}
}

func (a *App) createAgentProposalFromIntentResponse(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID string, req aiChatRequest, intent agentIntentResponse) bool {
	workflow := orchestrator.WorkflowFromIntent(intent.Intent, intent.Workflow)
	if !orchestrator.IsExamProposalWorkflow(workflow) {
		return false
	}
	if len(intent.MissingFields) > 0 {
		content := a.askLLMForErrorMessage(r.Context(), tenantID, userID, orchestrator.MissingFieldsSituation(), orchestrator.MissingFieldsDetail(intent.MissingFields))
		if content == "" {
			content = orchestrator.MissingFieldsMessage(intent.MissingFields)
		}
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
		writeJSON(w, http.StatusOK, map[string]any{"message": map[string]string{"role": "assistant", "content": content}, "sessionId": sessionID, "tokens": 0})
		return true
	}
	var cleanArgs []byte
	var preview string
	if workflow == orchestrator.WorkflowCreateExam {
		var args agentCreateExamArgs
		if err := json.Unmarshal(intent.Args, &args); err != nil {
			return false
		}
		args.ExamType = orchestrator.DefaultCreateExamType(args.ExamType)
		if fields := a.validateAgentCreateExamArgs(r.Context(), tenantID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = json.Marshal(args)
		preview = a.buildAgentCreateExamPreview(args)
	} else if workflow == orchestrator.WorkflowEditExam {
		var args agentEditExamArgs
		if err := json.Unmarshal(intent.Args, &args); err != nil {
			return false
		}
		args.ExamID = orchestrator.DefaultEntityID(args.ExamID, orchestrator.ActiveExamID(req.Shadow.ActiveEntities))
		if fields := a.validateAgentEditExamArgs(r.Context(), tenantID, userID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = json.Marshal(args)
		preview = a.buildAgentEditExamPreview(r.Context(), tenantID, args)
	} else {
		var args agentCreateExamSectionArgs
		if err := json.Unmarshal(intent.Args, &args); err != nil {
			return false
		}
		args.ExamID = orchestrator.DefaultEntityID(args.ExamID, orchestrator.ActiveExamID(req.Shadow.ActiveEntities))
		if fields := a.validateAgentCreateExamSectionArgs(r.Context(), tenantID, userID, args); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return true
		}
		cleanArgs, _ = json.Marshal(args)
		preview = a.buildAgentCreateExamSectionPreview(r.Context(), tenantID, args)
	}
	proposalID, err := a.createAgentProposal(r, tenantID, userID, sessionID, workflow, cleanArgs, preview)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "proposal_failed", "Could not create proposal", r)
		return true
	}
	content := preview
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, orchestrator.ChatMessageRoleAssistant(), content, orchestrator.ZeroTokenUsage())
	writeJSON(w, http.StatusOK, map[string]any{
		"message":    map[string]string{"role": "assistant", "content": content},
		"sessionId":  sessionID,
		"tokens":     0,
		"proposalId": proposalID,
		"proposal": map[string]any{
			"id":               proposalID,
			"proposalId":       proposalID,
			"workflow":         string(workflow),
			"toolName":         string(workflow),
			"preview":          preview,
			"confirmationText": preview,
		},
	})
	return true
}

func (a *App) genericAgentCreateExamIntent(intent agentIntentResponse) bool {
	if intent.Intent != string(orchestrator.WorkflowCreateExam) && intent.Workflow != string(orchestrator.WorkflowCreateExam) {
		return false
	}
	var args agentCreateExamArgs
	if err := json.Unmarshal(intent.Args, &args); err != nil {
		return false
	}
	return orchestrator.IsGenericCreateExamIntent(intent.Intent, intent.Workflow, args.Title)
}
