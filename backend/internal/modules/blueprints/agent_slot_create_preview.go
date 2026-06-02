package blueprints

import (
	"context"
	"fmt"
	"strings"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	"morfoschools/backend/internal/domain/curriculum"
	"morfoschools/backend/internal/domain/questions"
)

type AgentCreateBlueprintSlotsPreviewInput struct {
	ExamID   string
	Topic    string
	CPStatus string
	CPSource string
	Warnings []string
	Slots    []questions.BlueprintSlotDraft
}

func BuildAgentCreateBlueprintSlotsPreview(ctx context.Context, db Queryer, tenantID string, input AgentCreateBlueprintSlotsPreviewInput) string {
	var title string
	_ = db.QueryRowContext(ctx, `SELECT title FROM exams WHERE id=$1 AND tenant_id=$2`, input.ExamID, tenantID).Scan(&title)
	return FormatAgentCreateBlueprintSlotsPreview(title, input)
}

func FormatAgentCreateBlueprintSlotsPreview(examTitle string, input AgentCreateBlueprintSlotsPreviewInput) string {
	var b strings.Builder
	b.WriteString("Proposal: buat kisi-kisi")
	if examTitle != "" {
		b.WriteString(" untuk exam \"")
		b.WriteString(examTitle)
		b.WriteString("\"")
	}
	b.WriteString(".\n\n")
	if input.Topic != "" {
		b.WriteString("Topik: ")
		b.WriteString(input.Topic)
		b.WriteString("\n")
	}
	if input.CPStatus != "" {
		b.WriteString("CP context: ")
		b.WriteString(input.CPStatus)
		if input.CPSource != "" {
			b.WriteString(" / ")
			b.WriteString(input.CPSource)
		}
		b.WriteString("\n")
	}
	if len(input.Warnings) > 0 {
		b.WriteString("\nPeringatan:\n")
		for _, warning := range input.Warnings {
			b.WriteString("- ")
			b.WriteString(warning)
			b.WriteString("\n")
		}
	}
	b.WriteString("\nSlot yang akan dibuat:\n")
	for _, slot := range input.Slots {
		b.WriteString(fmt.Sprintf("%d. %s · %s · %s · %s\n", slot.Position, slot.MateriPokok, curriculum.NormalizeCognitiveLevel(slot.CognitiveLevel), slot.QuestionType, slot.IndikatorSoal))
	}
	b.WriteString("\nKonfirmasi untuk menyimpan kisi-kisi ini.")
	return b.String()
}

func AppendAgentCreateBlueprintSlotQualityWarnings(input AgentCreateBlueprintSlotsPreviewInput) AgentCreateBlueprintSlotsPreviewInput {
	input.Warnings = blueprintdomain.QualityWarnings(input.Slots, input.Warnings)
	return input
}
