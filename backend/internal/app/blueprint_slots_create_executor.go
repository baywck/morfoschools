package app

import (
	"context"
	"encoding/json"
	"fmt"
	questionsdomain "morfoschools/backend/internal/domain/questions"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func (a *App) executeAgentCreateBlueprintSlots(ctx context.Context, tenantID, userID string, raw json.RawMessage) (agentWorkflowResult, error) {
	var args agentCreateBlueprintSlotsArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return agentWorkflowResult{}, err
	}
	if fields := a.validateAgentCreateBlueprintSlotsArgs(ctx, tenantID, userID, args); len(fields) > 0 {
		return agentWorkflowResult{}, fmt.Errorf("invalid blueprint slot proposal")
	}
	tx, err := a.db.BeginTx(ctx, nil)
	if err != nil {
		return agentWorkflowResult{}, err
	}
	defer tx.Rollback()
	blueprintID, created, err := blueprintsmodule.CreateAgentBlueprintSlots(ctx, tx, tenantID, args.ExamID, toBlueprintModuleAgentSlotDrafts(args.Slots))
	if err != nil {
		return agentWorkflowResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return agentWorkflowResult{}, err
	}
	return agentWorkflowResult{Workflow: agentWorkflowCreateBlueprintSlots, Data: map[string]any{"examId": args.ExamID, "blueprintId": blueprintID, "createdSlots": created}}, nil
}

func toBlueprintModuleAgentSlotDrafts(slots []questionsdomain.BlueprintSlotDraft) []blueprintsmodule.AgentSlotDraft {
	out := make([]blueprintsmodule.AgentSlotDraft, 0, len(slots))
	for _, slot := range slots {
		out = append(out, blueprintsmodule.AgentSlotDraft{
			Position:            slot.Position,
			CapaianPembelajaran: slot.CapaianPembelajaran,
			ElemenCP:            slot.ElemenCP,
			TujuanPembelajaran:  slot.TujuanPembelajaran,
			MateriPokok:         slot.MateriPokok,
			CognitiveLevel:      slot.CognitiveLevel,
			IndikatorSoal:       slot.IndikatorSoal,
			QuestionType:        slot.QuestionType,
			Points:              slot.Points,
		})
	}
	return out
}
