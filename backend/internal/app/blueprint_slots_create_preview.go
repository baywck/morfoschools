package app

import (
	"context"
	"fmt"
	"strings"

	curriculumdomain "morfoschools/backend/internal/domain/curriculum"
)

func (a *App) buildAgentCreateBlueprintSlotsPreview(ctx context.Context, tenantID string, args agentCreateBlueprintSlotsArgs) string {
	var title string
	_ = a.db.QueryRowContext(ctx, `SELECT title FROM exams WHERE id=$1 AND tenant_id=$2`, args.ExamID, tenantID).Scan(&title)
	var b strings.Builder
	b.WriteString("Proposal: buat kisi-kisi")
	if title != "" {
		b.WriteString(" untuk exam \"")
		b.WriteString(title)
		b.WriteString("\"")
	}
	b.WriteString(".\n\n")
	if args.Topic != "" {
		b.WriteString("Topik: ")
		b.WriteString(args.Topic)
		b.WriteString("\n")
	}
	if args.CPStatus != "" {
		b.WriteString("CP context: ")
		b.WriteString(args.CPStatus)
		if args.CPSource != "" {
			b.WriteString(" / ")
			b.WriteString(args.CPSource)
		}
		b.WriteString("\n")
	}
	if len(args.Warnings) > 0 {
		b.WriteString("\nPeringatan:\n")
		for _, warning := range args.Warnings {
			b.WriteString("- ")
			b.WriteString(warning)
			b.WriteString("\n")
		}
	}
	b.WriteString("\nSlot yang akan dibuat:\n")
	for _, slot := range args.Slots {
		b.WriteString(fmt.Sprintf("%d. %s · %s · %s · %s\n", slot.Position, slot.MateriPokok, curriculumdomain.NormalizeCognitiveLevel(slot.CognitiveLevel), slot.QuestionType, slot.IndikatorSoal))
	}
	b.WriteString("\nKonfirmasi untuk menyimpan kisi-kisi ini.")
	return b.String()
}
