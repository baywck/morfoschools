package app

import (
	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	questionsdomain "morfoschools/backend/internal/domain/questions"
)

func appDraftsFromBlueprintSlots(slots []blueprint.SlotDraft) []questionsdomain.BlueprintSlotDraft {
	out := make([]questionsdomain.BlueprintSlotDraft, 0, len(slots))
	for _, slot := range slots {
		out = append(out, questionsdomain.BlueprintSlotDraft{
			Position:            slot.Position,
			CapaianPembelajaran: slot.CapaianPembelajaran,
			ElemenCP:            slot.ElemenCP,
			TujuanPembelajaran:  slot.TujuanPembelajaran,
			MateriPokok:         slot.MateriPokok,
			CognitiveLevel:      slot.CognitiveLevel,
			IndikatorSoal:       slot.IndikatorSoal,
			QuestionType:        slot.QuestionType,
			Points:              int(slot.Points),
		})
	}
	return out
}

func agentDraftMemoFromBlueprintEntry(entry blueprint.DraftEntry) orchestrator.BlueprintDraftMemo {
	return orchestrator.BlueprintDraftMemoFromEntry(entry, appDraftsFromBlueprintSlots(entry.Slots))
}
