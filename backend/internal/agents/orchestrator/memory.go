package orchestrator

import (
	"context"
	"encoding/json"
	"time"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	questionsdomain "morfoschools/backend/internal/domain/questions"
)

type SessionMemory struct {
	ActiveGoal           string                `json:"activeGoal,omitempty"`
	UserPreferences      []string              `json:"userPreferences,omitempty"`
	BlueprintDraftLedger blueprint.DraftLedger `json:"blueprintDraftLedger,omitempty"`
	UpdatedAt            string                `json:"updatedAt,omitempty"`
}

type BlueprintDraftMemo struct {
	DraftID   string                               `json:"draftId"`
	Range     string                               `json:"range,omitempty"`
	Status    string                               `json:"status"`
	Source    string                               `json:"source,omitempty"`
	Slots     []questionsdomain.BlueprintSlotDraft `json:"slots,omitempty"`
	CreatedAt string                               `json:"createdAt,omitempty"`
}

func LoadSessionMemory(ctx context.Context, db agentruntime.Store, tenantID, sessionID, scopeKey string) SessionMemory {
	if db == nil || sessionID == "" {
		return SessionMemory{}
	}
	raw, err := agentruntime.LoadSessionMemoryJSON(ctx, db, tenantID, sessionID, scopeKey)
	if err != nil || len(raw) == 0 {
		return SessionMemory{}
	}
	var mem SessionMemory
	_ = json.Unmarshal(raw, &mem)
	return mem
}

func SaveSessionMemory(ctx context.Context, db agentruntime.Execer, tenantID, sessionID, scopeKey string, mem SessionMemory) {
	if db == nil || sessionID == "" {
		return
	}
	mem.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	raw, _ := json.Marshal(mem)
	_ = agentruntime.SaveSessionMemoryJSON(ctx, db, tenantID, sessionID, scopeKey, raw)
}

func BlueprintSlotDraftsFromAgentSlots(slots []blueprint.SlotDraft) []questionsdomain.BlueprintSlotDraft {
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

func BlueprintDraftMemoFromEntry(entry blueprint.DraftEntry, slots []questionsdomain.BlueprintSlotDraft) BlueprintDraftMemo {
	createdAt := ""
	if !entry.CreatedAt.IsZero() {
		createdAt = entry.CreatedAt.UTC().Format(time.RFC3339)
	}
	return BlueprintDraftMemo{
		DraftID:   entry.ID,
		Range:     DraftEntryRange(entry),
		Status:    string(entry.Status),
		Source:    string(entry.Source),
		Slots:     slots,
		CreatedAt: createdAt,
	}
}

func DraftEntryRange(entry blueprint.DraftEntry) string {
	if len(entry.Slots) == 0 {
		return ""
	}
	return IntString(entry.Slots[0].Position) + "-" + IntString(entry.Slots[len(entry.Slots)-1].Position)
}

func IntString(n int) string {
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

func LatestBlueprintDraft(mem SessionMemory, convert func(blueprint.DraftEntry) BlueprintDraftMemo) (BlueprintDraftMemo, bool) {
	if entry, ok := blueprint.LatestActiveDraft(mem.BlueprintDraftLedger); ok {
		return convert(entry), true
	}
	return BlueprintDraftMemo{}, false
}
