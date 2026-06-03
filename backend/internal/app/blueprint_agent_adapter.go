package app

import (
	"context"
	"encoding/json"
	"fmt"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	"strings"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
	"morfoschools/backend/internal/platform/textutil"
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
	mem := orchestrator.LoadSessionMemory(ctx, s.app.db, "", sessionID, "exam:"+examID)
	if mem.BlueprintDraftLedger.Version == 0 {
		mem.BlueprintDraftLedger.Version = 1
	}
	return mem.BlueprintDraftLedger, nil
}

func (s blueprintAgentStoreAdapter) LoadSlotsByPosition(ctx context.Context, tenantID, examID string, positions []int) ([]blueprint.SlotSummary, error) {
	rows, err := blueprintsmodule.LoadAgentSlotPayloadsByPosition(ctx, s.app.db, tenantID, examID, positions)
	if err != nil {
		return nil, err
	}
	out := make([]blueprint.SlotSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, slotPayloadSummary(row.ID, row.Position, fromDomainSlotPayload(row.Payload)))
	}
	return out, nil
}

func (s blueprintAgentStoreAdapter) BuildSlotEdits(ctx context.Context, req blueprint.Request, slots []blueprint.SlotSummary) ([]blueprint.SlotEdit, error) {
	edits := make([]blueprint.SlotEdit, 0, len(slots))
	for _, slot := range slots {
		before := slotPayloadFromSummary(slot)
		after, handled := s.app.buildDeterministicBlueprintSlotRepair(ctx, req.TenantID, req.ExamID, req.Message, before)
		var err error
		if !handled {
			after, err = s.app.generateBlueprintSlotEditDraft(ctx, req.TenantID, req.UserID, slot.ID, req.Message, before)
		}
		if err != nil {
			return nil, err
		}
		merged := fromDomainSlotPayload(blueprintdomain.MergeSlotPayload(toDomainSlotPayload(before), toDomainSlotPayload(after)))
		merged = s.app.repairBlueprintSlotEditPayload(ctx, req.TenantID, req.ExamID, merged)
		if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(ctx, s.app.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
			return tenancymodule.LoadTenantEducationProfile(ctx, s.app.db, tenantID)
		}, req.TenantID, toDomainSlotPayload(merged)); len(errs) > 0 {
			return nil, fmt.Errorf("invalid blueprint slot edit: %s", orchestrator.MustJSON(errs))
		}
		diff := orchestrator.BuildSlotEditDiff(slotPayloadComparableInput(before), slotPayloadComparableInput(merged))
		edits = append(edits, blueprint.SlotEdit{SlotID: slot.ID, Before: slot, After: blueprintDraftFromSlotPayload(slot.Position, merged), Diff: blueprintDiffsFromApp(diff)})
	}
	return edits, nil
}

func (s blueprintAgentStoreAdapter) SaveDraftEntry(ctx context.Context, entry blueprint.DraftEntry) error {
	if entry.SessionID == "" {
		return nil
	}
	scopeKey := "global"
	if entry.ExamID != "" {
		scopeKey = "exam:" + entry.ExamID
	}
	mem := orchestrator.LoadSessionMemory(ctx, s.app.db, "", entry.SessionID, scopeKey)
	mem.BlueprintDraftLedger = blueprint.AppendDraftEntry(mem.BlueprintDraftLedger, entry, 12)
	orchestrator.SaveSessionMemory(ctx, s.app.db, "", entry.SessionID, scopeKey, mem)
	return nil
}

func (s blueprintAgentStoreAdapter) CreateProposal(ctx context.Context, req blueprint.Request, plan blueprint.ProposalPlan) (blueprint.ProposalRef, error) {
	if err := blueprint.ValidateProposalPlan(plan, blueprint.DefaultPolicy); err != nil {
		return blueprint.ProposalRef{}, err
	}
	if plan.Workflow == blueprint.WorkflowEditBlueprintSlots {
		return s.createEditBlueprintSlotsProposal(ctx, req, plan)
	}
	if plan.Workflow != blueprint.WorkflowCreateBlueprintSlots {
		return blueprint.ProposalRef{}, fmt.Errorf("blueprint proposal workflow %q is not wired yet", plan.Workflow)
	}
	args := agentCreateBlueprintSlotsArgs{
		ExamID:      req.ExamID,
		Topic:       "Draft kisi-kisi yang sudah disetujui",
		Slots:       orchestrator.BlueprintSlotDraftsFromAgentSlots(plan.Slots),
		Confirmable: true,
	}
	if curr, err := s.app.ensureExamCurriculumContext(ctx, req.TenantID, req.ExamID); err == nil {
		args.Warnings = append(args.Warnings, curr.Warnings...)
		args.CPStatus = curr.Status
		args.CPSource = curr.Source
		args.Slots = blueprint.RepairLegacySlotDrafts(args.Slots, blueprintCurriculumFromApp(curr))
		if curr.Status != "ready" {
			args.Warnings = append(args.Warnings, "CP resmi belum siap; kisi-kisi wajib diverifikasi manual sebelum dipakai.")
		}
	}
	service := s.app.blueprintAgentWorkflowService()
	args = fromBlueprintModuleCreateSlotsArgs(service.AppendCreateBlueprintSlotQualityWarnings(toBlueprintModuleCreateSlotsArgs(args)))
	if fields := service.ValidateCreateBlueprintSlots(ctx, req.TenantID, req.UserID, toBlueprintModuleCreateSlotsArgs(args)); len(fields) > 0 {
		return blueprint.ProposalRef{}, fmt.Errorf("invalid blueprint proposal: %s", orchestrator.MustJSON(fields))
	}
	raw, _ := json.Marshal(args)
	preview := service.BuildCreateBlueprintSlotsPreview(ctx, req.TenantID, toBlueprintModuleCreateSlotsArgs(args))
	proposalID, err := agentruntime.CreateProposal(ctx, s.app.db, agentruntime.CreateProposalInput{TenantID: req.TenantID, UserID: req.UserID, SessionID: req.SessionID, Workflow: string(orchestrator.WorkflowCreateBlueprintSlots), Args: raw, Preview: preview})
	if err != nil {
		return blueprint.ProposalRef{}, err
	}
	return blueprint.ProposalRef{ID: proposalID, ProposalID: proposalID, Workflow: string(orchestrator.WorkflowCreateBlueprintSlots), ToolName: string(orchestrator.WorkflowCreateBlueprintSlots), Preview: preview, ConfirmationText: preview}, nil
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
		{Role: "system", Content: "BlueprintAgentContext JSON: " + orchestrator.MustJSON(req.Context)},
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
		{Role: "system", Content: "BlueprintAgentContext JSON: " + orchestrator.MustJSON(req.Context)},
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

func (s blueprintAgentStoreAdapter) createEditBlueprintSlotsProposal(ctx context.Context, req blueprint.Request, plan blueprint.ProposalPlan) (blueprint.ProposalRef, error) {
	items := make([]agentEditBlueprintSlotArgs, 0, len(plan.Items))
	previews := make([]string, 0, len(plan.Items))
	for _, item := range plan.Items {
		before := slotPayloadFromSummary(item.Before)
		after := slotPayloadFromDraft(item.After)
		items = append(items, agentEditBlueprintSlotArgs{SlotID: item.SlotID, Instruction: req.Message, Before: before, After: after})
		warnings := blueprintsmodule.BlueprintSlotEditWarnings(ctx, s.app.db, item.SlotID)
		previews = append(previews, fmt.Sprintf("Slot %d\n%s", item.Before.Position, blueprint.RenderSlotEditPreview(item.Diff, warnings)))
	}
	workflow := orchestrator.WorkflowEditBlueprintSlot
	var raw []byte
	if len(items) == 1 {
		raw, _ = json.Marshal(items[0])
	} else {
		workflow = orchestrator.WorkflowEditBlueprintSlots
		raw, _ = json.Marshal(agentEditBlueprintSlotsArgs{Items: items})
	}
	preview := strings.Join(previews, "\n\n---\n\n")
	proposalID, err := agentruntime.CreateProposal(ctx, s.app.db, agentruntime.CreateProposalInput{TenantID: req.TenantID, UserID: req.UserID, SessionID: req.SessionID, Workflow: string(workflow), Args: raw, Preview: preview})
	if err != nil {
		return blueprint.ProposalRef{}, err
	}
	return blueprint.ProposalRef{ID: proposalID, ProposalID: proposalID, Workflow: string(workflow), ToolName: string(workflow), Preview: preview, ConfirmationText: preview}, nil
}

func slotPayloadFromDraft(slot blueprint.SlotDraft) slotPayload {
	points := slot.Points
	return slotPayload{CapaianPembelajaran: textutil.StringPtrIfNotEmpty(slot.CapaianPembelajaran), ElemenCP: textutil.StringPtrIfNotEmpty(slot.ElemenCP), TujuanPembelajaran: textutil.StringPtrIfNotEmpty(slot.TujuanPembelajaran), MateriPokok: textutil.StringPtrIfNotEmpty(slot.MateriPokok), CognitiveLevel: textutil.StringPtrIfNotEmpty(slot.CognitiveLevel), IndikatorSoal: textutil.StringPtrIfNotEmpty(slot.IndikatorSoal), QuestionType: textutil.StringPtrIfNotEmpty(slot.QuestionType), Points: &points}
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

func slotPayloadSummary(slotID string, position int, payload slotPayload) blueprint.SlotSummary {
	return blueprint.SlotSummary{ID: slotID, Position: position, ElemenCP: orchestrator.StringPtrValue(payload.ElemenCP), CapaianPembelajaran: orchestrator.StringPtrValue(payload.CapaianPembelajaran), TujuanPembelajaran: orchestrator.StringPtrValue(payload.TujuanPembelajaran), MateriPokok: orchestrator.StringPtrValue(payload.MateriPokok), CognitiveLevel: orchestrator.StringPtrValue(payload.CognitiveLevel), Difficulty: orchestrator.StringPtrValue(payload.Difficulty), IndikatorSoal: orchestrator.StringPtrValue(payload.IndikatorSoal), QuestionType: orchestrator.StringPtrValue(payload.QuestionType)}
}

func slotPayloadFromSummary(slot blueprint.SlotSummary) slotPayload {
	return slotPayload{CapaianPembelajaran: textutil.StringPtrIfNotEmpty(slot.CapaianPembelajaran), ElemenCP: textutil.StringPtrIfNotEmpty(slot.ElemenCP), TujuanPembelajaran: textutil.StringPtrIfNotEmpty(slot.TujuanPembelajaran), MateriPokok: textutil.StringPtrIfNotEmpty(slot.MateriPokok), CognitiveLevel: textutil.StringPtrIfNotEmpty(slot.CognitiveLevel), Difficulty: textutil.StringPtrIfNotEmpty(slot.Difficulty), IndikatorSoal: textutil.StringPtrIfNotEmpty(slot.IndikatorSoal), QuestionType: textutil.StringPtrIfNotEmpty(slot.QuestionType)}
}

func blueprintDraftFromSlotPayload(position int, payload slotPayload) blueprint.SlotDraft {
	points := 0.0
	if payload.Points != nil {
		points = *payload.Points
	}
	return blueprint.SlotDraft{Position: position, CapaianPembelajaran: orchestrator.StringPtrValue(payload.CapaianPembelajaran), ElemenCP: orchestrator.StringPtrValue(payload.ElemenCP), TujuanPembelajaran: orchestrator.StringPtrValue(payload.TujuanPembelajaran), MateriPokok: orchestrator.StringPtrValue(payload.MateriPokok), CognitiveLevel: orchestrator.StringPtrValue(payload.CognitiveLevel), IndikatorSoal: orchestrator.StringPtrValue(payload.IndikatorSoal), QuestionType: orchestrator.StringPtrValue(payload.QuestionType), Points: points}
}

func blueprintDiffsFromApp(diff []blueprintSlotAIDiff) []blueprint.SlotEditDiff {
	out := make([]blueprint.SlotEditDiff, 0, len(diff))
	for _, item := range diff {
		out = append(out, blueprint.SlotEditDiff{Field: item.Field, Label: item.Label, Before: item.Before, After: item.After})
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
