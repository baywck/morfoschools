package orchestrator

import (
	blueprint "morfoschools/backend/internal/agents/blueprint"
)

type BlueprintContextSlotSource = ContextSlotSummary

type BlueprintAuditIssueInput = ContextBlueprintIssue

func BlueprintSlotsFromContext(slots []ContextSlotSummary) []blueprint.SlotSummary {
	out := make([]blueprint.SlotSummary, 0, len(slots))
	for _, slot := range slots {
		out = append(out, blueprint.SlotSummary{Position: slot.Position, ElemenCP: slot.ElemenCP, CapaianPembelajaran: slot.CapaianPembelajaran, TujuanPembelajaran: slot.TujuanPembelajaran, MateriPokok: slot.MateriPokok, CognitiveLevel: slot.CognitiveLevel, IndikatorSoal: slot.IndikatorSoal, QuestionType: slot.QuestionType, Connected: slot.Connected})
	}
	return out
}

func BlueprintIssuesFromContext(issues []ContextBlueprintIssue) []blueprint.AuditIssue {
	out := make([]blueprint.AuditIssue, 0, len(issues))
	for _, issue := range issues {
		out = append(out, blueprint.AuditIssue{Severity: blueprint.Severity(issue.Severity), Code: issue.Code, Field: issue.Field, Positions: issue.Positions, Message: issue.Message})
	}
	return out
}

func BlueprintDiffsFromSlotEditDiff(diff []SlotEditDiff) []blueprint.SlotEditDiff {
	out := make([]blueprint.SlotEditDiff, 0, len(diff))
	for _, item := range diff {
		out = append(out, blueprint.SlotEditDiff{Field: item.Field, Label: item.Label, Before: item.Before, After: item.After})
	}
	return out
}
