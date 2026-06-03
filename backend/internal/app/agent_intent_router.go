package app

import (
	"encoding/json"
	"fmt"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	"net/http"
	"strings"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	agentruntime "morfoschools/backend/internal/agents/runtime"
)

type agentIntentResponse struct {
	Intent        string          `json:"intent"`
	Workflow      string          `json:"workflow,omitempty"`
	Args          json.RawMessage `json:"args"`
	MissingFields []string        `json:"missingFields"`
}

func (a *App) tryCreateAgentProposalFromIntent(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID string, req aiChatRequest) bool {
	lower := strings.ToLower(req.Message)

	if isAgentExamDeleteIntent(lower) {
		content := a.askLLMForErrorMessage(r.Context(), tenantID, userID, "User ingin menghapus ujian melalui chat", "AI tidak memiliki izin untuk menghapus ujian. Penghapusan harus dilakukan langsung oleh user dari halaman Exams.")
		if content == "" {
			content = "Saya tidak bisa menghapus ujian lewat chat. Silakan hapus langsung dari halaman Exams."
		}
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, "assistant", content, 0)
		writeJSON(w, http.StatusOK, map[string]any{"message": map[string]string{"role": "assistant", "content": content}, "sessionId": sessionID, "tokens": 0})
		return true
	}
	isBlueprintPage := isBlueprintPageRequest(req)
	if isBlueprintPage && strings.Contains(lower, "hapus") {
		content := "Saya tidak bisa menghapus slot kisi-kisi lewat chat. Untuk duplikasi, hapus slot langsung dari UI atau minta saya membuat proposal edit agar slot duplikat diganti menjadi konten baru."
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, "assistant", content, 0)
		writeJSON(w, http.StatusOK, map[string]any{"message": map[string]string{"role": "assistant", "content": content}, "sessionId": sessionID, "tokens": 0})
		return true
	}
	if isBlueprintPage && (classifyShortReply(lower) == "affirm" || blueprint.IsDraftSaveRequest(lower)) {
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
		if !isAgentExamMutationCandidate(lower) {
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
		intent := agentIntentResponse{Intent: classification.Workflow, Workflow: classification.Workflow, Args: classification.Args}
		return a.createAgentProposalFromIntentResponse(w, r, tenantID, userID, sessionID, req, intent)
	}
	intent, err := a.extractAgentIntent(r.Context(), tenantID, userID, roles, sessionID, req)
	if err != nil {
		if fallback, ok := a.fallbackCreateExamIntent(r.Context(), tenantID, sessionID, req.Message); ok {
			intent = fallback
		} else {
			return false
		}
	} else if (intent.Intent == "discussion" || genericAgentCreateExamIntent(intent)) && strings.Contains(lower, "buat") {
		if fallback, ok := a.fallbackCreateExamIntent(r.Context(), tenantID, sessionID, req.Message); ok {
			intent = fallback
		}
	}
	return a.createAgentProposalFromIntentResponse(w, r, tenantID, userID, sessionID, req, intent)
}

func (a *App) createAgentProposalFromIntentResponse(w http.ResponseWriter, r *http.Request, tenantID, userID, sessionID string, req aiChatRequest, intent agentIntentResponse) bool {
	workflow := orchestrator.Workflow(intent.Workflow)
	if workflow == "" && intent.Intent == string(orchestrator.WorkflowCreateExam) {
		workflow = orchestrator.WorkflowCreateExam
	}
	if workflow == "" && intent.Intent == string(orchestrator.WorkflowEditExam) {
		workflow = orchestrator.WorkflowEditExam
	}
	if workflow == "" && intent.Intent == string(orchestrator.WorkflowCreateExamSection) {
		workflow = orchestrator.WorkflowCreateExamSection
	}
	if workflow != orchestrator.WorkflowCreateExam && workflow != orchestrator.WorkflowEditExam && workflow != orchestrator.WorkflowCreateExamSection {
		return false
	}
	if len(intent.MissingFields) > 0 {
		content := a.askLLMForErrorMessage(r.Context(), tenantID, userID, "User ingin membuat proposal tapi informasi belum lengkap", fmt.Sprintf("Field yang dibutuhkan: %s", strings.Join(intent.MissingFields, ", ")))
		if content == "" {
			content = "Saya butuh info berikut dulu sebelum membuat proposal: " + strings.Join(intent.MissingFields, ", ")
		}
		_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, "assistant", content, 0)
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
		if args.ExamType == "" {
			args.ExamType = "quiz"
		}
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
		if args.ExamID == "" {
			args.ExamID = req.Shadow.ActiveEntities["examId"]
		}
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
		if args.ExamID == "" {
			args.ExamID = req.Shadow.ActiveEntities["examId"]
		}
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
	_ = agentruntime.AppendMessage(r.Context(), a.db, sessionID, "assistant", content, 0)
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

func genericAgentCreateExamIntent(intent agentIntentResponse) bool {
	if intent.Intent != string(orchestrator.WorkflowCreateExam) && intent.Workflow != string(orchestrator.WorkflowCreateExam) {
		return false
	}
	var args agentCreateExamArgs
	if err := json.Unmarshal(intent.Args, &args); err != nil {
		return false
	}
	return strings.TrimSpace(args.Title) == "" || strings.EqualFold(strings.TrimSpace(args.Title), "Ujian Baru")
}

func isAgentExamMutationCandidate(lower string) bool {
	mutationWords := []string{"buat", "create", "bikin", "buatkan", "membuat", "tambah", "tambahkan", "ubah", "edit", "update", "ganti", "set", "aktifkan", "nonaktifkan", "namanya", "judulnya", "judul"}
	examWords := []string{"exam", "exams", "ujian", "tes", "kuis", "section", "bagian", "sesi", "kisi-kisi", "blueprint"}
	hasMutation := false
	for _, word := range mutationWords {
		if strings.Contains(lower, word) {
			hasMutation = true
			break
		}
	}
	if !hasMutation {
		return false
	}
	for _, word := range examWords {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

func isAgentExamDeleteIntent(lower string) bool {
	deleteWords := []string{"hapus", "delete", "remove", "buang"}
	examWords := []string{"exam", "exams", "ujian", "tes", "kuis"}
	hasDelete := false
	for _, word := range deleteWords {
		if strings.Contains(lower, word) {
			hasDelete = true
			break
		}
	}
	if !hasDelete {
		return false
	}
	for _, word := range examWords {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}
