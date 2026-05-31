package app

import (
	"morfoschools/backend/internal/domain/curriculum"
	"morfoschools/backend/internal/domain/questions"
)

type curriculumIssueSeverity = curriculum.IssueSeverity

type curriculumIssue = curriculum.Issue

type questionQualityIssue = questions.QualityIssue

type agentQuestionOptionDraft = questions.OptionDraft

type agentQuestionDraft = questions.QuestionDraft

type agentBlueprintSlotDraft = questions.BlueprintSlotDraft

const (
	curriculumIssueError   = curriculum.IssueError
	curriculumIssueWarning = curriculum.IssueWarning
)

func validateKurikulumMerdekaBlueprintSlot(slot agentBlueprintSlotDraft) []curriculumIssue {
	return curriculum.ValidateKurikulumMerdekaBlueprintSlot(curriculum.BlueprintSlot{
		CapaianPembelajaran: slot.CapaianPembelajaran,
		ElemenCP:            slot.ElemenCP,
		TujuanPembelajaran:  slot.TujuanPembelajaran,
		MateriPokok:         slot.MateriPokok,
		CognitiveLevel:      slot.CognitiveLevel,
		IndikatorSoal:       slot.IndikatorSoal,
		QuestionType:        slot.QuestionType,
	})
}

func hasBlockingCurriculumIssues(issues []curriculumIssue) bool {
	return curriculum.HasBlockingIssues(issues)
}

func validateAgentQuestionQuality(q agentQuestionDraft, slot *agentBlueprintSlotDraft) []questionQualityIssue {
	return questions.ValidateQuestionQuality(q, slot)
}

func hasBlockingQuestionQualityIssues(issues []questionQualityIssue) bool {
	return questions.HasBlockingQualityIssues(issues)
}

func normalizeCognitiveLevel(level string) string {
	return curriculum.NormalizeCognitiveLevel(level)
}

func normalizeQuestionType(v string) string {
	return questions.NormalizeQuestionType(v)
}
