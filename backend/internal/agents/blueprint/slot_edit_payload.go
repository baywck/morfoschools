package blueprint

import (
	"encoding/json"
	"strings"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
)

func ParseSlotEditPayload(content string) (blueprintdomain.SlotPayload, error) {
	var wrapped struct {
		Slot *blueprintdomain.SlotPayload `json:"slot"`
	}
	if err := json.Unmarshal([]byte(content), &wrapped); err == nil && wrapped.Slot != nil && SlotPayloadHasEditableValue(*wrapped.Slot) {
		return *wrapped.Slot, nil
	}
	var flat blueprintdomain.SlotPayload
	if err := json.Unmarshal([]byte(content), &flat); err != nil {
		return blueprintdomain.SlotPayload{}, err
	}
	return flat, nil
}

func SlotPayloadHasEditableValue(p blueprintdomain.SlotPayload) bool {
	return hasText(p.CapaianPembelajaran) || hasText(p.ElemenCP) || hasText(p.TujuanPembelajaran) || hasText(p.MateriPokok) || hasText(p.Kelas) || hasText(p.Semester) || hasText(p.CognitiveLevel) || hasText(p.Difficulty) || hasText(p.IndikatorSoal) || hasText(p.QuestionType) || p.Points != nil
}

func hasText(v *string) bool {
	return v != nil && strings.TrimSpace(*v) != ""
}
