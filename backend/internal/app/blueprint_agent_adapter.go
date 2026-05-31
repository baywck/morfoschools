package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	blueprint "morfoschools/backend/internal/app/agents/blueprint"
)

type blueprintAgentStoreAdapter struct {
	app *App
}

func (s blueprintAgentStoreAdapter) LoadContext(ctx context.Context, req blueprint.Request) (blueprint.Context, error) {
	pack := s.app.buildAgentContextPack(ctx, req.TenantID, req.SessionID, map[string]string{"examId": req.ExamID}, req.Message)
	bpCtx := blueprintContextFromPack(pack)
	if req.ExamID != "" {
		if curr, err := s.app.ensureExamCurriculumContext(ctx, req.TenantID, req.ExamID); err == nil {
			bpCtx.Curriculum = blueprintCurriculumFromApp(curr)
		}
	}
	return bpCtx, nil
}

func (s blueprintAgentStoreAdapter) LoadAuditFacts(ctx context.Context, tenantID, examID string) (blueprint.AuditFacts, error) {
	facts := s.app.auditAgentBlueprintSlots(ctx, tenantID, examID)
	return blueprint.AuditFacts{Source: facts.Source, TotalSlots: facts.TotalSlots, TopIssues: blueprintIssuesFromApp(facts.TopIssues)}, nil
}

func (s blueprintAgentStoreAdapter) LoadDraftLedger(ctx context.Context, sessionID, examID string) (blueprint.DraftLedger, error) {
	mem := s.app.loadAgentSessionMemory(ctx, "", sessionID, "exam:"+examID)
	if mem.BlueprintDraftLedger.Version == 0 {
		mem.BlueprintDraftLedger.Version = 1
	}
	return mem.BlueprintDraftLedger, nil
}

func (s blueprintAgentStoreAdapter) SaveDraftEntry(ctx context.Context, entry blueprint.DraftEntry) error {
	if entry.SessionID == "" {
		return nil
	}
	scopeKey := "global"
	if entry.ExamID != "" {
		scopeKey = "exam:" + entry.ExamID
	}
	mem := s.app.loadAgentSessionMemory(ctx, "", entry.SessionID, scopeKey)
	mem.BlueprintDraftLedger = blueprint.AppendDraftEntry(mem.BlueprintDraftLedger, entry, 12)
	s.app.saveAgentSessionMemory(ctx, "", entry.SessionID, scopeKey, mem)
	return nil
}

func (s blueprintAgentStoreAdapter) CreateProposal(ctx context.Context, req blueprint.Request, plan blueprint.ProposalPlan) (blueprint.ProposalRef, error) {
	if err := blueprint.ValidateProposalPlan(plan, blueprint.DefaultPolicy); err != nil {
		return blueprint.ProposalRef{}, err
	}
	if plan.Workflow != blueprint.WorkflowCreateBlueprintSlots {
		return blueprint.ProposalRef{}, fmt.Errorf("blueprint proposal workflow %q is not wired yet", plan.Workflow)
	}
	args := agentCreateBlueprintSlotsArgs{
		ExamID:      req.ExamID,
		Topic:       "Draft kisi-kisi yang sudah disetujui",
		Slots:       appDraftsFromBlueprintSlots(plan.Slots),
		Confirmable: true,
	}
	if curr, err := s.app.ensureExamCurriculumContext(ctx, req.TenantID, req.ExamID); err == nil {
		args.Warnings = append(args.Warnings, curr.Warnings...)
		args.CPStatus = curr.Status
		args.CPSource = curr.Source
		args = repairMemoryBlueprintSlots(args, curr)
		if curr.Status != "ready" {
			args.Warnings = append(args.Warnings, "CP resmi belum siap; kisi-kisi wajib diverifikasi manual sebelum dipakai.")
		}
	}
	args = appendBlueprintSlotQualityWarnings(args)
	if fields := s.app.validateAgentCreateBlueprintSlotsArgs(ctx, req.TenantID, req.UserID, args); len(fields) > 0 {
		return blueprint.ProposalRef{}, fmt.Errorf("invalid blueprint proposal: %s", mustJSON(fields))
	}
	raw, _ := json.Marshal(args)
	preview := s.app.buildAgentCreateBlueprintSlotsPreview(ctx, req.TenantID, args)
	var proposalID string
	var nullableSession any = nil
	if req.SessionID != "" {
		nullableSession = req.SessionID
	}
	if err := s.app.db.QueryRowContext(ctx, `
		INSERT INTO agent_proposals (tenant_id, user_id, session_id, workflow, args, preview, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, now() + interval '30 minutes')
		RETURNING id::text`, req.TenantID, req.UserID, nullableSession, string(agentWorkflowCreateBlueprintSlots), raw, preview).Scan(&proposalID); err != nil {
		return blueprint.ProposalRef{}, err
	}
	return blueprint.ProposalRef{ID: proposalID, ProposalID: proposalID, Workflow: string(agentWorkflowCreateBlueprintSlots), ToolName: string(agentWorkflowCreateBlueprintSlots), Preview: preview, ConfirmationText: preview}, nil
}

type blueprintAgentLLMAdapter struct {
	app      *App
	tenantID string
	userID   string
	roles    []string
}

func (l blueprintAgentLLMAdapter) Complete(ctx context.Context, req blueprint.LLMRequest) (blueprint.LLMResponse, error) {
	provider, err := l.app.resolveAIProvider(ctx, &AuthContext{UserID: l.userID, Roles: l.roles, EffectiveTenantID: &l.tenantID}, l.tenantID)
	if err != nil {
		return blueprint.LLMResponse{}, err
	}
	messages := []llmMessage{
		{Role: "system", Content: req.SystemPrompt},
		{Role: "system", Content: "BlueprintAgentContext JSON: " + mustJSON(req.Context)},
		{Role: "user", Content: req.UserPrompt},
	}
	resp, err := l.app.callLLMWithProviderOptions(ctx, provider, messages, 0.35, 12000, nil)
	if err != nil {
		return blueprint.LLMResponse{}, err
	}
	if len(resp.Choices) == 0 {
		return blueprint.LLMResponse{}, errEmptyLLMResponse()
	}
	return blueprint.LLMResponse{Content: resp.Choices[0].Message.Content, Tokens: resp.Usage.TotalTokens}, nil
}

func (l blueprintAgentLLMAdapter) CompleteJSON(ctx context.Context, req blueprint.LLMRequest, out any) error {
	provider, err := l.app.resolveAIProvider(ctx, &AuthContext{UserID: l.userID, Roles: l.roles, EffectiveTenantID: &l.tenantID}, l.tenantID)
	if err != nil {
		return err
	}
	messages := []llmMessage{
		{Role: "system", Content: req.SystemPrompt},
		{Role: "system", Content: "BlueprintAgentContext JSON: " + mustJSON(req.Context)},
		{Role: "user", Content: req.UserPrompt},
	}
	resp, err := l.app.callLLMWithProviderOptions(ctx, provider, messages, 0.25, 12000, map[string]any{"type": "json_object"})
	if err != nil {
		return err
	}
	if len(resp.Choices) == 0 {
		return errEmptyLLMResponse()
	}
	content := strings.TrimSpace(resp.Choices[0].Message.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)
	if start := strings.Index(content, "{"); start >= 0 {
		if end := strings.LastIndex(content, "}"); end > start {
			content = content[start : end+1]
		}
	}
	return json.Unmarshal([]byte(content), out)
}

func errEmptyLLMResponse() error {
	return fmt.Errorf("empty LLM response")
}

func blueprintContextFromPack(pack agentContextPack) blueprint.Context {
	ctx := blueprint.Context{
		Exam: blueprint.ExamContext{ID: pack.ExamID, SubjectName: pack.Exam.SubjectName, GradeLevel: pack.Exam.GradeLevel, Phase: pack.Exam.Phase, CPStatus: pack.Exam.CPStatus, CPSource: pack.Exam.CPSource},
		Curriculum: blueprint.CurriculumContext{
			Warnings: pack.Notes,
		},
		Blueprint: blueprint.BlueprintContext{ExistingSlotCount: pack.Blueprint.ExistingSlotCount, Slots: blueprintSlotsFromApp(pack.Blueprint.Slots), RequestedSlots: blueprintSlotsFromApp(pack.Blueprint.RequestedSlots)},
	}
	if pack.BlueprintAudit.Source != "" {
		audit := blueprint.AuditFacts{Source: pack.BlueprintAudit.Source, TotalSlots: pack.BlueprintAudit.TotalSlots, TopIssues: blueprintIssuesFromApp(pack.BlueprintAudit.TopIssues)}
		ctx.Audit = &audit
	}
	return ctx
}

func blueprintCurriculumFromApp(curr examCurriculumContextResponse) blueprint.CurriculumContext {
	out := blueprint.CurriculumContext{Warnings: curr.Warnings}
	if curr.Reference != nil {
		out.Reference = &blueprint.CurriculumReference{GeneralCP: curr.Reference.GeneralCP}
	}
	for _, element := range curr.Elements {
		out.Elements = append(out.Elements, blueprint.CurriculumElement{Name: element.Name, Content: element.Content})
	}
	return out
}

func blueprintSlotsFromApp(slots []agentContextSlotSummary) []blueprint.SlotSummary {
	out := make([]blueprint.SlotSummary, 0, len(slots))
	for _, slot := range slots {
		out = append(out, blueprint.SlotSummary{Position: slot.Position, ElemenCP: slot.ElemenCP, CapaianPembelajaran: slot.CapaianPembelajaran, TujuanPembelajaran: slot.TujuanPembelajaran, MateriPokok: slot.MateriPokok, CognitiveLevel: slot.CognitiveLevel, IndikatorSoal: slot.IndikatorSoal, QuestionType: slot.QuestionType, Connected: slot.Connected})
	}
	return out
}

func blueprintIssuesFromApp(issues []agentContextBlueprintIssue) []blueprint.AuditIssue {
	out := make([]blueprint.AuditIssue, 0, len(issues))
	for _, issue := range issues {
		out = append(out, blueprint.AuditIssue{Severity: blueprint.Severity(issue.Severity), Code: issue.Code, Field: issue.Field, Positions: issue.Positions, Message: issue.Message})
	}
	return out
}
