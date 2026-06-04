package app

import (
	"context"
	"strings"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	"morfoschools/backend/internal/platform/sqldb"
	"morfoschools/backend/internal/platform/textutil"
)

func (a *App) buildAgentContextPack(ctx context.Context, tenantID, sessionID string, active map[string]string, userMessage ...string) orchestrator.ContextPack {
	deps := orchestrator.ContextPackBuilderDeps{
		LoadScopedExam: a.examIDFromAgentSessionScope,
		LoadMemory: func(ctx context.Context, scopeKey string) orchestrator.SessionMemory {
			return orchestrator.LoadSessionMemory(ctx, sqldb.New(a.db), tenantID, sessionID, scopeKey)
		},
		LoadRecent: func(ctx context.Context, sessionID string) []orchestrator.ContextMessage {
			return a.loadAgentRecentMessages(ctx, sessionID, 50, 8000)
		},
		LoadBlueprint:         a.loadAgentBlueprintContext,
		LoadBlueprintAudit:    a.auditAgentBlueprintSlots,
		LoadRequestedSlots:    a.loadRequestedBlueprintSlots,
		IsBlueprintAuditQuery: blueprint.IsAuditRequest,
		LoadExam: func(ctx context.Context, tenantID, examID string) (orchestrator.ContextExam, []string, bool) {
			ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
			if err != nil {
				return orchestrator.ContextExam{}, nil, false
			}
			return orchestrator.ContextExamFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(ctxResp)), ctxResp.Warnings, true
		},
	}
	return orchestrator.BuildContextPack(ctx, tenantID, sessionID, active, deps, userMessage...)
}

func (a *App) examIDFromAgentSessionScope(ctx context.Context, sessionID string) (string, string) {
	if a.db == nil || orchestrator.EmptyScopedSession(sessionID) {
		return "", ""
	}
	scopeKey, err := agentruntime.LoadSessionScopeKey(ctx, sqldb.New(a.db), sessionID)
	if err != nil {
		return "", ""
	}
	examID, ok := orchestrator.ExamIDFromScopeKey(scopeKey)
	if !ok {
		return "", orchestrator.ScopeKeyOrGlobal(scopeKey)
	}
	return examID, orchestrator.ScopeKeyOrGlobal(scopeKey)
}

func (a *App) loadAgentRecentMessages(ctx context.Context, sessionID string, limit, maxChars int) []orchestrator.ContextMessage {
	if !orchestrator.HasSessionStore(sessionID, a.db != nil) {
		return nil
	}
	messages, err := agentruntime.LoadRecentMessages(ctx, sqldb.New(a.db), sessionID, limit)
	if err != nil {
		return nil
	}
	inputs := make([]orchestrator.RecentMessageInput, 0, len(messages))
	for _, message := range messages {
		inputs = append(inputs, orchestrator.RecentMessageInput{Role: message.Role, Content: message.Content})
	}
	return orchestrator.ContextMessagesFromRuntimeMessages(inputs, maxChars, textutil.TruncateForPrompt)
}

func (a *App) loadRequestedBlueprintSlots(ctx context.Context, tenantID, examID, message string) []orchestrator.ContextSlotSummary {
	positions := blueprint.ExtractSlotPositions(message)
	if len(positions) == 0 || !orchestrator.HasExamContextStore(examID, a.db != nil) {
		return nil
	}
	out := make([]orchestrator.ContextSlotSummary, 0, len(positions))
	for _, position := range positions {
		slot, ok := a.loadAgentBlueprintSlotSummaryByPosition(ctx, tenantID, examID, position)
		if ok {
			out = append(out, slot)
		}
	}
	return out
}

func (a *App) loadAgentBlueprintSlotSummaryByPosition(ctx context.Context, tenantID, examID string, position int) (orchestrator.ContextSlotSummary, bool) {
	slot, ok := blueprintsmodule.LoadAgentContextSlotByPosition(ctx, a.db, tenantID, examID, position)
	if !ok {
		return orchestrator.EmptyContextSlotSummary(), false
	}
	return orchestrator.ContextSlotSummaryFromSource(orchestrator.ContextSlotSource{
		Position:            slot.Position,
		ElemenCP:            slot.ElemenCP,
		CapaianPembelajaran: slot.CapaianPembelajaran,
		TujuanPembelajaran:  slot.TujuanPembelajaran,
		MateriPokok:         slot.MateriPokok,
		CognitiveLevel:      slot.CognitiveLevel,
		QuestionType:        slot.QuestionType,
		IndikatorSoal:       slot.IndikatorSoal,
		Connected:           slot.Connected,
	}), true
}

func (a *App) loadAgentBlueprintContext(ctx context.Context, tenantID, examID string) orchestrator.ContextBlueprint {
	defer func() {
		if r := recover(); r != nil {
			a.logger.Error("loadAgentBlueprintContext recovered", "panic", r)
		}
	}()
	bp := orchestrator.EmptyContextBlueprint()
	if !orchestrator.HasExamContextStore(examID, a.db != nil) {
		return bp
	}
	loaded, err := blueprintsmodule.LoadAgentBlueprintContext(ctx, a.db, tenantID, examID)
	if err != nil {
		a.logger.Error("loadAgentBlueprintContext query failed", "tenantID", tenantID, "examID", examID, "error", err)
		return bp
	}
	return orchestrator.ContextBlueprintFromSource(orchestrator.BlueprintContextSource{
		ExistingSlotCount:      loaded.ExistingSlotCount,
		ByElement:              loaded.ByElement,
		ByCognitiveLevel:       loaded.ByCognitiveLevel,
		ByQuestionType:         loaded.ByQuestionType,
		Slots:                  agentContextSlotSources(loaded.Slots),
		RecentMaterials:        loaded.RecentMaterials,
		RecentIndicators:       loaded.RecentIndicators,
		PotentialDuplicateHint: loaded.PotentialDuplicateHint,
	})
}

func agentContextSlotSummary(slot blueprintsmodule.AgentContextSlotSummary) orchestrator.ContextSlotSummary {
	return agentContextSlotSource(slot)
}

func agentContextSlotSources(slots []blueprintsmodule.AgentContextSlotSummary) []orchestrator.ContextSlotSummary {
	out := make([]orchestrator.ContextSlotSummary, 0, len(slots))
	for _, slot := range slots {
		out = append(out, agentContextSlotSource(slot))
	}
	return out
}

func agentContextSlotSource(slot blueprintsmodule.AgentContextSlotSummary) orchestrator.BlueprintContextSlotSource {
	return orchestrator.ContextSlotSummary{
		Position:            slot.Position,
		ElemenCP:            slot.ElemenCP,
		CapaianPembelajaran: slot.CapaianPembelajaran,
		TujuanPembelajaran:  slot.TujuanPembelajaran,
		MateriPokok:         slot.MateriPokok,
		CognitiveLevel:      slot.CognitiveLevel,
		QuestionType:        slot.QuestionType,
		IndikatorSoal:       slot.IndikatorSoal,
		Connected:           slot.Connected,
	}
}
