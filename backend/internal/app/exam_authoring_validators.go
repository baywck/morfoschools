package app

import (
	"fmt"
	"strings"

	questiondomain "morfoschools/backend/internal/domain/questions"
)

type generatedQuestionDraft struct {
	QuestionType  string
	Content       string
	Explanation   string
	CorrectAnswer string
	Options       []questionOption
	Grouped       bool
}

type authoringValidationIssue = questiondomain.AuthoringValidationIssue

func validateGeneratedQuestionDraft(policy examAuthoringPolicy, d generatedQuestionDraft) []authoringValidationIssue {
	return questiondomain.ValidateGeneratedQuestionDraft(toQuestionRules(policy.QuestionRules), toDomainQuestionDraft(d))
}

func appendAuthoringWarnings(sb *strings.Builder, issues []authoringValidationIssue) {
	warnCount := 0
	for _, issue := range issues {
		if issue.Severity != "warning" {
			continue
		}
		if warnCount == 0 {
			sb.WriteString("\n⚠️ **Catatan kualitas:**\n")
		}
		warnCount++
		sb.WriteString(fmt.Sprintf("- %s: %s\n", issue.Field, issue.Message))
	}
}

func toDomainQuestionDraft(d generatedQuestionDraft) questiondomain.GeneratedQuestionDraft {
	options := make([]questiondomain.QuestionOptionDraft, 0, len(d.Options))
	for _, opt := range d.Options {
		options = append(options, questiondomain.QuestionOptionDraft{Content: opt.Content, IsCorrect: opt.IsCorrect})
	}
	return questiondomain.GeneratedQuestionDraft{
		QuestionType:  d.QuestionType,
		Content:       d.Content,
		Explanation:   d.Explanation,
		CorrectAnswer: d.CorrectAnswer,
		Options:       options,
		Grouped:       d.Grouped,
	}
}

func toQuestionRules(r generatedQuestionRules) questiondomain.QuestionRules {
	return questiondomain.QuestionRules{
		DefaultQuestionType:       r.DefaultQuestionType,
		MinStandaloneWords:        r.MinStandaloneWords,
		MinStandaloneSent:         r.MinStandaloneSent,
		RequireExplanation:        r.RequireExplanation,
		DefaultOptionCount:        r.DefaultOptionCount,
		AllowConstructedResponse:  r.AllowConstructedResponse,
		RequireHomogeneousOptions: r.RequireHomogeneousOptions,
	}
}
