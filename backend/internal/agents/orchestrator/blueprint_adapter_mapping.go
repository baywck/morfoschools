package orchestrator

import (
	blueprint "morfoschools/backend/internal/agents/blueprint"
)

type BlueprintContextSlotSource = ContextSlotSummary

type BlueprintAuditIssueInput = ContextBlueprintIssue

type ExamCurriculumContextInput struct {
	SubjectName string
	GradeLevel  string
	Phase       string
	CPStatus    string
	CPSource    string
	GeneralCP   string
	Elements    []CurriculumElementInput
	Warnings    []string
}

func DiscussionPromptFromExamCurriculum(examID string, in ExamCurriculumContextInput) DiscussionPromptInput {
	out := DiscussionPromptInput{ExamID: examID, SubjectName: in.SubjectName, GradeLevel: in.GradeLevel, Phase: in.Phase, CPStatus: in.CPStatus, CPSource: in.CPSource, Warnings: in.Warnings, GeneralCP: in.GeneralCP}
	for _, element := range in.Elements {
		out.Elements = append(out.Elements, DiscussionPromptElement{Name: element.Name, Content: element.Content})
	}
	return out
}

func ContextExamFromExamCurriculum(in ExamCurriculumContextInput) ContextExam {
	return ContextExamFromCurriculum(ContextExamInput{SubjectName: in.SubjectName, GradeLevel: in.GradeLevel, Phase: in.Phase, CPStatus: in.CPStatus, CPSource: in.CPSource})
}

func BlueprintCurriculumFromExamCurriculum(in ExamCurriculumContextInput) blueprint.CurriculumContext {
	return BlueprintCurriculumFromInput(CurriculumContextInput{GeneralCP: in.GeneralCP, Elements: in.Elements, Warnings: in.Warnings})
}

type CurriculumContextInput struct {
	GeneralCP string
	Elements  []CurriculumElementInput
	Warnings  []string
}

type CurriculumElementInput struct {
	Name    string
	Content string
}

func BlueprintCurriculumFromInput(in CurriculumContextInput) blueprint.CurriculumContext {
	ctx := blueprint.CurriculumContext{Warnings: in.Warnings}
	if in.GeneralCP != "" {
		ctx.Reference = &blueprint.CurriculumReference{GeneralCP: in.GeneralCP}
	}
	for _, element := range in.Elements {
		ctx.Elements = append(ctx.Elements, blueprint.CurriculumElement{Name: element.Name, Content: element.Content})
	}
	return ctx
}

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
