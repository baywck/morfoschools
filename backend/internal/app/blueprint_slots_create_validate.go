package app

import (
	"context"
	"strings"

	domainblueprints "morfoschools/backend/internal/domain/blueprints"
)

func (a *App) validateAgentCreateBlueprintSlotsArgs(ctx context.Context, tenantID, userID string, args agentCreateBlueprintSlotsArgs) map[string]string {
	fields := map[string]string{}
	if strings.TrimSpace(args.ExamID) == "" {
		fields["examId"] = "Exam aktif wajib tersedia"
	} else if !a.agentCanWriteExam(ctx, tenantID, userID, args.ExamID) {
		fields["examId"] = "Anda tidak punya akses tulis ke exam ini"
	}
	existingPositions := map[int]bool{}
	if strings.TrimSpace(args.ExamID) != "" {
		rows, err := a.db.QueryContext(ctx, `
			SELECT s.position
			  FROM exam_blueprint_slots s
			  JOIN exam_blueprints b ON b.id=s.exam_blueprint_id
			 WHERE b.tenant_id=$1 AND b.exam_id=$2`, tenantID, args.ExamID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var position int
				if rows.Scan(&position) == nil && position > 0 {
					existingPositions[position] = true
				}
			}
		}
	}
	for key, message := range domainblueprints.ValidateCreateSlots(domainblueprints.CreateSlotsArgs{ExamID: args.ExamID, Slots: args.Slots}, existingPositions) {
		fields[key] = message
	}
	return fields
}

func appendBlueprintSlotQualityWarnings(args agentCreateBlueprintSlotsArgs) agentCreateBlueprintSlotsArgs {
	args.Warnings = domainblueprints.QualityWarnings(args.Slots, args.Warnings)
	return args
}
