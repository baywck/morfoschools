package app

import (
	"context"
	"encoding/json"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"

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
	bpCtx := orchestrator.BlueprintAgentContextFromPack(pack)
	if req.ExamID != "" {
		if curr, err := s.app.ensureExamCurriculumContext(ctx, req.TenantID, req.ExamID); err == nil {
			bpCtx.Curriculum = orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(curr))
		}
	}
	return bpCtx, nil
}

func (s blueprintAgentStoreAdapter) LoadAuditFacts(ctx context.Context, tenantID, examID string) (blueprint.AuditFacts, error) {
	return orchestrator.BlueprintAuditFactsFromContext(s.app.auditAgentBlueprintSlots(ctx, tenantID, examID)), nil
}

func (s blueprintAgentStoreAdapter) LoadDraftLedger(ctx context.Context, sessionID, examID string) (blueprint.DraftLedger, error) {
	mem := orchestrator.LoadSessionMemory(ctx, s.app.db, "", sessionID, blueprint.DraftLedgerScopeKey(examID))
	return blueprint.EnsureDraftLedgerVersion(mem.BlueprintDraftLedger), nil
}

func (s blueprintAgentStoreAdapter) LoadSlotsByPosition(ctx context.Context, tenantID, examID string, positions []int) ([]blueprint.SlotSummary, error) {
	rows, err := blueprintsmodule.LoadAgentSlotPayloadsByPosition(ctx, s.app.db, tenantID, examID, positions)
	if err != nil {
		return nil, err
	}
	return blueprint.SlotSummariesFromPayloads(rows, func(row blueprintsmodule.AgentSlotPayloadRow) blueprint.SlotSummary {
		return slotPayloadSummary(row.ID, row.Position, fromDomainSlotPayload(row.Payload))
	}), nil
}

func (s blueprintAgentStoreAdapter) BuildSlotEdits(ctx context.Context, req blueprint.Request, slots []blueprint.SlotSummary) ([]blueprint.SlotEdit, error) {
	return blueprint.SlotEditsFromSlots(slots, func(slot blueprint.SlotSummary) (blueprint.SlotEdit, error) {
		before := slotPayloadFromSummary(slot)
		after, handled := s.app.buildDeterministicBlueprintSlotRepair(ctx, req.TenantID, req.ExamID, req.Message, before)
		var err error
		if !handled {
			after, err = s.app.generateBlueprintSlotEditDraft(ctx, req.TenantID, req.UserID, slot.ID, req.Message, before)
		}
		if err != nil {
			return blueprint.SlotEdit{}, err
		}
		merged := fromDomainSlotPayload(blueprintdomain.MergeSlotPayload(toDomainSlotPayload(before), toDomainSlotPayload(after)))
		merged = s.app.repairBlueprintSlotEditPayload(ctx, req.TenantID, req.ExamID, merged)
		if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(ctx, s.app.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
			return tenancymodule.LoadTenantEducationProfile(ctx, s.app.db, tenantID)
		}, req.TenantID, toDomainSlotPayload(merged)); len(errs) > 0 {
			return blueprint.SlotEdit{}, orchestrator.InvalidBlueprintSlotEditError(orchestrator.MustJSON(errs))
		}
		diff := orchestrator.BuildSlotEditDiff(slotPayloadComparableInputFromApp(before), slotPayloadComparableInputFromApp(merged))
		return blueprint.NewSlotEdit(slot.ID, slot, blueprintDraftFromSlotPayload(slot.Position, merged), orchestrator.BlueprintDiffsFromSlotEditDiff(diff)), nil
	})
}

func (s blueprintAgentStoreAdapter) SaveDraftEntry(ctx context.Context, entry blueprint.DraftEntry) error {
	if entry.SessionID == "" {
		return nil
	}
	scopeKey := blueprint.DraftLedgerScopeKey(entry.ExamID)
	mem := orchestrator.LoadSessionMemory(ctx, s.app.db, "", entry.SessionID, scopeKey)
	mem.BlueprintDraftLedger = blueprint.AppendDraftEntryWithDefaultLimit(mem.BlueprintDraftLedger, entry)
	orchestrator.SaveSessionMemory(ctx, s.app.db, "", entry.SessionID, scopeKey, mem)
	return nil
}

func (s blueprintAgentStoreAdapter) CreateProposal(ctx context.Context, req blueprint.Request, plan blueprint.ProposalPlan) (blueprint.ProposalRef, error) {
	if err := blueprint.ValidateCreateOrEditProposalPlan(plan); err != nil {
		return blueprint.ProposalRef{}, err
	}
	if blueprint.IsEditProposalWorkflow(plan.Workflow) {
		return s.createEditBlueprintSlotsProposal(ctx, req, plan)
	}
	if !blueprint.IsCreateProposalWorkflow(plan.Workflow) {
		return blueprint.ProposalRef{}, orchestrator.UnwiredBlueprintProposalWorkflowError(plan.Workflow)
	}
	topic, confirmable, slots := blueprint.NewCreateSlotsProposalArgs(req.ExamID, plan.Slots, orchestrator.BlueprintSlotDraftsFromAgentSlots)
	args := agentCreateBlueprintSlotsArgs{ExamID: req.ExamID, Topic: topic, Slots: slots, Confirmable: confirmable}
	service := s.app.blueprintAgentWorkflowService()
	return blueprint.CreateSlotsProposal(ctx, blueprint.CreateSlotsProposalInput[agentCreateBlueprintSlotsArgs]{Request: req, Plan: plan, InitialArgs: args}, blueprint.CreateSlotsProposalDeps[agentCreateBlueprintSlotsArgs]{
		Workflow: string(orchestrator.WorkflowCreateBlueprintSlots),
		ApplyCurriculum: func(ctx context.Context, args agentCreateBlueprintSlotsArgs) (agentCreateBlueprintSlotsArgs, error) {
			if curr, err := s.app.ensureExamCurriculumContext(ctx, req.TenantID, req.ExamID); err == nil {
				args.Slots = blueprint.RepairLegacySlotDrafts(args.Slots, orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(curr)))
				args = blueprint.ApplyCreateSlotsCurriculum(args, curr.Status, curr.Source, curr.Warnings, func(args agentCreateBlueprintSlotsArgs, status, source string, warnings []string) agentCreateBlueprintSlotsArgs {
					args.CPStatus = status
					args.CPSource = source
					args.Warnings = append(args.Warnings, warnings...)
					return args
				})
			}
			return args, nil
		},
		Prepare: func(ctx context.Context, args agentCreateBlueprintSlotsArgs) (agentCreateBlueprintSlotsArgs, map[string]string, error) {
			moduleArgs := service.AppendCreateBlueprintSlotQualityWarnings(toBlueprintModuleCreateSlotsArgs(args))
			fields := service.ValidateCreateBlueprintSlots(ctx, req.TenantID, req.UserID, moduleArgs)
			return fromBlueprintModuleCreateSlotsArgs(moduleArgs), fields, nil
		},
		Encode: func(args agentCreateBlueprintSlotsArgs) ([]byte, error) {
			return blueprintsmodule.EncodeAgentCreateBlueprintSlotsArgs(toBlueprintModuleCreateSlotsArgs(args))
		},
		Preview: func(ctx context.Context, args agentCreateBlueprintSlotsArgs) string {
			return service.BuildCreateBlueprintSlotsPreview(ctx, req.TenantID, toBlueprintModuleCreateSlotsArgs(args))
		},
		Persist: func(ctx context.Context, input blueprint.PersistProposalInput) (string, error) {
			return agentruntime.CreateProposal(ctx, s.app.db, agentruntime.NewCreateProposalInput(input.TenantID, input.UserID, input.SessionID, input.Workflow, input.Args, input.Preview))
		},
		InvalidFields: func(fields map[string]string) error {
			return orchestrator.InvalidBlueprintProposalError(orchestrator.MustJSON(fields))
		},
	})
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
	messages := blueprint.LLMMessages(req)
	temperature, maxTokens, extra := blueprint.TextCompletionOptions()
	resp, err := l.app.callLLMWithProviderOptions(ctx, provider, messages, temperature, maxTokens, extra)
	if err != nil {
		return blueprint.LLMResponse{}, err
	}
	llmResp, ok := blueprint.LLMResponseFromAI(resp)
	if !ok {
		return blueprint.LLMResponse{}, orchestrator.EmptyLLMResponseError()
	}
	return llmResp, nil
}

func (l blueprintAgentLLMAdapter) CompleteJSON(ctx context.Context, req blueprint.LLMRequest, out any) error {
	provider, err := l.app.resolveAIProvider(ctx, &AuthContext{UserID: l.userID, Roles: l.roles, EffectiveTenantID: &l.tenantID}, l.tenantID)
	if err != nil {
		return err
	}
	messages := blueprint.LLMMessages(req)
	temperature, maxTokens, extra := blueprint.JSONCompletionOptions()
	resp, err := l.app.callLLMWithProviderOptions(ctx, provider, messages, temperature, maxTokens, extra)
	if err != nil {
		return err
	}
	content, ok := blueprint.LLMJSONContentFromAI(resp)
	if !ok {
		return orchestrator.EmptyLLMResponseError()
	}
	return json.Unmarshal([]byte(content), out)
}

func (s blueprintAgentStoreAdapter) createEditBlueprintSlotsProposal(ctx context.Context, req blueprint.Request, plan blueprint.ProposalPlan) (blueprint.ProposalRef, error) {
	editItems := blueprint.BuildEditProposalItems(plan.Items, req.Message, func(item blueprint.SlotEdit, instruction string) agentEditBlueprintSlotArgs {
		return agentEditBlueprintSlotArgs{SlotID: item.SlotID, Instruction: instruction, Before: slotPayloadFromSummary(item.Before), After: slotPayloadFromDraft(item.After)}
	}, func(slotID string) []string {
		return blueprintsmodule.BlueprintSlotEditWarnings(ctx, s.app.db, slotID)
	})
	items, previews := blueprint.SplitEditProposalArgs(editItems)
	moduleItems := make([]blueprintsmodule.AgentEditBlueprintSlotArgs, 0, len(items))
	for _, item := range items {
		moduleItems = append(moduleItems, toBlueprintModuleEditSlotArgs(item))
	}
	preview := blueprint.BuildEditProposalPreview(previews)
	return blueprint.EditSlotsProposal(ctx, blueprint.EditSlotsProposalInput[blueprintsmodule.AgentEditBlueprintSlotArgs]{Request: req, Plan: plan, Items: moduleItems, Preview: preview}, blueprint.EditSlotsProposalDeps[blueprintsmodule.AgentEditBlueprintSlotArgs]{
		Workflow: func(items []blueprintsmodule.AgentEditBlueprintSlotArgs) string {
			workflow, _ := blueprintsmodule.EncodeAgentEditBlueprintSlotProposal(items)
			return workflow
		},
		Encode: func(items []blueprintsmodule.AgentEditBlueprintSlotArgs) ([]byte, error) {
			_, raw := blueprintsmodule.EncodeAgentEditBlueprintSlotProposal(items)
			return raw, nil
		},
		Persist: func(ctx context.Context, input blueprint.PersistProposalInput) (string, error) {
			return agentruntime.CreateProposal(ctx, s.app.db, agentruntime.NewCreateProposalInput(input.TenantID, input.UserID, input.SessionID, input.Workflow, input.Args, input.Preview))
		},
	})
}

func (s blueprintAgentStoreAdapter) persistBlueprintProposalRef(ctx context.Context, input blueprint.PersistProposalInput) (blueprint.ProposalRef, error) {
	return blueprint.PersistProposalRef(ctx, input, func(ctx context.Context, input blueprint.PersistProposalInput) (string, error) {
		return agentruntime.CreateProposal(ctx, s.app.db, agentruntime.NewCreateProposalInput(input.TenantID, input.UserID, input.SessionID, input.Workflow, input.Args, input.Preview))
	})
}

func slotPayloadFromDraft(slot blueprint.SlotDraft) slotPayload {
	return slotPayloadFromBlueprintSource(blueprint.SlotPayloadSourceFromDraft(slot, textutil.StringPtrIfNotEmpty))
}

func slotPayloadSummary(slotID string, position int, payload slotPayload) blueprint.SlotSummary {
	return blueprint.SlotSummaryFromPayload(slotID, position, blueprintSourceFromSlotPayload(payload), orchestrator.StringPtrValue)
}

func slotPayloadFromSummary(slot blueprint.SlotSummary) slotPayload {
	return slotPayloadFromBlueprintSource(blueprint.SlotPayloadSourceFromSummary(slot, textutil.StringPtrIfNotEmpty))
}

func blueprintDraftFromSlotPayload(position int, payload slotPayload) blueprint.SlotDraft {
	return blueprint.SlotDraftFromPayload(position, blueprintSourceFromSlotPayload(payload), orchestrator.StringPtrValue)
}

func slotPayloadFromBlueprintSource(payload blueprint.SlotPayloadSource) slotPayload {
	return slotPayload{CapaianPembelajaran: payload.CapaianPembelajaran, ElemenCP: payload.ElemenCP, TujuanPembelajaran: payload.TujuanPembelajaran, MateriPokok: payload.MateriPokok, CognitiveLevel: payload.CognitiveLevel, Difficulty: payload.Difficulty, IndikatorSoal: payload.IndikatorSoal, QuestionType: payload.QuestionType, Points: payload.Points}
}

func blueprintSourceFromSlotPayload(payload slotPayload) blueprint.SlotPayloadSource {
	return blueprint.SlotPayloadSource{CapaianPembelajaran: payload.CapaianPembelajaran, ElemenCP: payload.ElemenCP, TujuanPembelajaran: payload.TujuanPembelajaran, MateriPokok: payload.MateriPokok, CognitiveLevel: payload.CognitiveLevel, Difficulty: payload.Difficulty, IndikatorSoal: payload.IndikatorSoal, QuestionType: payload.QuestionType, Points: payload.Points}
}
