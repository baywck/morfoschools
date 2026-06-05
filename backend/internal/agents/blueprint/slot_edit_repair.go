package blueprint

import (
	"strings"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
)

func BuildDeterministicCPRepair(instruction string, before blueprintdomain.SlotPayload, curriculum CurriculumContext) (blueprintdomain.SlotPayload, bool) {
	_ = instruction
	_ = before
	_ = curriculum
	return blueprintdomain.SlotPayload{}, false
}

func RepairSlotEditPayload(payload blueprintdomain.SlotPayload, elements []CurriculumElement) blueprintdomain.SlotPayload {
	_ = elements
	return payload
}

func shouldDeterministicCPRepair(instruction string, beforeCP, beforeElement *string) bool {
	lower := strings.ToLower(instruction)
	return hasText(beforeElement) && !hasText(beforeCP) && (strings.Contains(lower, "cp") || strings.Contains(lower, "capaian pembelajaran"))
}

func normalizeLookupKey(value string) string {
	return strings.Join(strings.Fields(strings.ToLower(value)), " ")
}
