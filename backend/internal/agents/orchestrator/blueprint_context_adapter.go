package orchestrator

import blueprint "morfoschools/backend/internal/agents/blueprint"

func BlueprintAgentContextFromPack(pack ContextPack) blueprint.Context {
	ctx := blueprint.Context{
		Exam: blueprint.ExamContext{ID: pack.ExamID, SubjectName: pack.Exam.SubjectName, GradeLevel: pack.Exam.GradeLevel, Phase: pack.Exam.Phase, CPStatus: pack.Exam.CPStatus, CPSource: pack.Exam.CPSource},
		Curriculum: blueprint.CurriculumContext{
			Warnings: pack.Notes,
		},
		Blueprint: blueprint.BlueprintContext{ExistingSlotCount: pack.Blueprint.ExistingSlotCount, Slots: BlueprintSlotsFromContext(pack.Blueprint.Slots), RequestedSlots: BlueprintSlotsFromContext(pack.Blueprint.RequestedSlots)},
	}
	if pack.BlueprintAudit.Source != "" {
		audit := blueprint.AuditFacts{Source: pack.BlueprintAudit.Source, TotalSlots: pack.BlueprintAudit.TotalSlots, TopIssues: BlueprintIssuesFromContext(pack.BlueprintAudit.TopIssues)}
		ctx.Audit = &audit
	}
	return ctx
}
