package orchestrator

import "context"

type ContextPackBuilderDeps struct {
	LoadScopedExam        func(context.Context, string) (string, string)
	LoadMemory            func(context.Context, string) SessionMemory
	LoadRecent            func(context.Context, string) []ContextMessage
	LoadExam              func(context.Context, string, string) (ContextExam, []string, bool)
	LoadBlueprint         func(context.Context, string, string) ContextBlueprint
	LoadBlueprintAudit    func(context.Context, string, string) ContextBlueprintAudit
	LoadRequestedSlots    func(context.Context, string, string, string) []ContextSlotSummary
	IsBlueprintAuditQuery func(...string) bool
}

func BuildContextPack(ctx context.Context, tenantID, sessionID string, active map[string]string, deps ContextPackBuilderDeps, userMessage ...string) ContextPack {
	pack := ContextPack{SessionID: sessionID}
	pack.ExamID = ActiveExamID(active)
	scopeKey := DeriveScopeKey(active)
	if pack.ExamID == "" && deps.LoadScopedExam != nil {
		if scopedExamID, scopedKey := deps.LoadScopedExam(ctx, sessionID); scopedExamID != "" {
			pack.ExamID = scopedExamID
			if scopeKey == "global" {
				scopeKey = scopedKey
			}
		}
	}
	if deps.LoadMemory != nil {
		pack.Memory = deps.LoadMemory(ctx, scopeKey)
	}
	pack.QualityRubric = BlueprintQualityRubric()
	if deps.LoadRecent != nil {
		pack.Recent = deps.LoadRecent(ctx, sessionID)
	}
	if pack.ExamID == "" {
		return pack
	}
	if deps.LoadExam != nil {
		if exam, warnings, ok := deps.LoadExam(ctx, tenantID, pack.ExamID); ok {
			pack.Exam = exam
			for _, warning := range warnings {
				pack.Notes = append(pack.Notes, "CP warning: "+warning)
			}
		}
	}
	if deps.LoadBlueprint != nil {
		pack.Blueprint = deps.LoadBlueprint(ctx, tenantID, pack.ExamID)
	}
	if deps.LoadBlueprintAudit != nil && deps.IsBlueprintAuditQuery != nil && deps.IsBlueprintAuditQuery(userMessage...) {
		pack.BlueprintAudit = deps.LoadBlueprintAudit(ctx, tenantID, pack.ExamID)
	}
	if deps.LoadRequestedSlots != nil && len(userMessage) > 0 {
		pack.Blueprint.RequestedSlots = deps.LoadRequestedSlots(ctx, tenantID, pack.ExamID, userMessage[0])
	}
	return pack
}
