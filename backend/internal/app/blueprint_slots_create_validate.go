package app

import (
	"context"
	"strings"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func (a *App) validateAgentCreateBlueprintSlotsArgs(ctx context.Context, tenantID, userID string, args agentCreateBlueprintSlotsArgs) map[string]string {
	fields := map[string]string{}
	if strings.TrimSpace(args.ExamID) == "" {
		fields["examId"] = "Exam aktif wajib tersedia"
	} else if !a.agentCanWriteExam(ctx, tenantID, userID, args.ExamID) {
		fields["examId"] = "Anda tidak punya akses tulis ke exam ini"
	}
	for key, message := range blueprintsmodule.ValidateAgentCreateBlueprintSlots(ctx, a.db, tenantID, args.ExamID, args.Slots) {
		fields[key] = message
	}
	return fields
}

func appendBlueprintSlotQualityWarnings(args agentCreateBlueprintSlotsArgs) agentCreateBlueprintSlotsArgs {
	input := blueprintsmodule.AppendAgentCreateBlueprintSlotQualityWarnings(blueprintsmodule.AgentCreateBlueprintSlotsPreviewInput{
		Warnings: args.Warnings,
		Slots:    args.Slots,
	})
	args.Warnings = input.Warnings
	return args
}
