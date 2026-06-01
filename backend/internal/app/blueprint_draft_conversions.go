package app

import (
	questionsdomain "morfoschools/backend/internal/domain/questions"
	"time"

	blueprint "morfoschools/backend/internal/agents/blueprint"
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

func agentDraftMemoFromBlueprintEntry(entry blueprint.DraftEntry) agentBlueprintDraftMemo {
	createdAt := ""
	if !entry.CreatedAt.IsZero() {
		createdAt = entry.CreatedAt.UTC().Format(time.RFC3339)
	}
	return agentBlueprintDraftMemo{
		DraftID:   entry.ID,
		Range:     blueprintEntryRange(entry),
		Status:    string(entry.Status),
		Source:    string(entry.Source),
		Slots:     appDraftsFromBlueprintSlots(entry.Slots),
		CreatedAt: createdAt,
	}
}

func blueprintEntryRange(entry blueprint.DraftEntry) string {
	if len(entry.Slots) == 0 {
		return ""
	}
	return intString(entry.Slots[0].Position) + "-" + intString(entry.Slots[len(entry.Slots)-1].Position)
}

func intString(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	buf := [20]byte{}
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
