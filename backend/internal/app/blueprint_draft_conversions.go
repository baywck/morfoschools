package app

import (
	"strings"
	"time"

	blueprint "morfoschools/backend/internal/app/agents/blueprint"
)

func examIDFromScopeKey(scopeKey string) string {
	scopeKey = strings.TrimSpace(scopeKey)
	if strings.HasPrefix(scopeKey, "exam:") {
		return strings.TrimSpace(strings.TrimPrefix(scopeKey, "exam:"))
	}
	return ""
}

func blueprintSlotsFromAppDrafts(slots []agentBlueprintSlotDraft) []blueprint.SlotDraft {
	out := make([]blueprint.SlotDraft, 0, len(slots))
	for _, slot := range slots {
		out = append(out, blueprint.SlotDraft{
			Position:            slot.Position,
			CapaianPembelajaran: slot.CapaianPembelajaran,
			ElemenCP:            slot.ElemenCP,
			TujuanPembelajaran:  slot.TujuanPembelajaran,
			MateriPokok:         slot.MateriPokok,
			CognitiveLevel:      slot.CognitiveLevel,
			IndikatorSoal:       slot.IndikatorSoal,
			QuestionType:        slot.QuestionType,
			Points:              float64(slot.Points),
		})
	}
	return out
}

func appDraftsFromBlueprintSlots(slots []blueprint.SlotDraft) []agentBlueprintSlotDraft {
	out := make([]agentBlueprintSlotDraft, 0, len(slots))
	for _, slot := range slots {
		out = append(out, agentBlueprintSlotDraft{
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

func agentDraftMemoFromBlueprintEntry(entry blueprint.DraftEntry) agentBlueprintDraftMemo {
	createdAt := ""
	if !entry.CreatedAt.IsZero() {
		createdAt = entry.CreatedAt.UTC().Format(time.RFC3339)
	}
	return agentBlueprintDraftMemo{
		DraftID:   entry.ID,
		Range:     inferDraftRange(appDraftsFromBlueprintSlots(entry.Slots)),
		Status:    string(entry.Status),
		Source:    string(entry.Source),
		Slots:     appDraftsFromBlueprintSlots(entry.Slots),
		CreatedAt: createdAt,
	}
}
