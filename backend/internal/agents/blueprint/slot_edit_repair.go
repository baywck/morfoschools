package blueprint

import (
	"strings"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
)

func BuildDeterministicCPRepair(instruction string, before blueprintdomain.SlotPayload, curriculum CurriculumContext) (blueprintdomain.SlotPayload, bool) {
	if !shouldDeterministicCPRepair(instruction, before.CapaianPembelajaran, before.ElemenCP) {
		return blueprintdomain.SlotPayload{}, false
	}
	if before.ElemenCP == nil {
		return blueprintdomain.SlotPayload{}, false
	}
	cp := CPForElement(curriculum, *before.ElemenCP)
	if !hasText(&cp) {
		return blueprintdomain.SlotPayload{}, false
	}
	after := before
	after.CapaianPembelajaran = &cp
	return after, true
}

func RepairSlotEditPayload(payload blueprintdomain.SlotPayload, elements []CurriculumElement) blueprintdomain.SlotPayload {
	if !hasText(payload.ElemenCP) {
		return payload
	}
	wanted := normalizeLookupKey(*payload.ElemenCP)
	for _, el := range elements {
		if normalizeLookupKey(el.Name) == wanted {
			name := strings.TrimSpace(el.Name)
			payload.ElemenCP = &name
			if strings.TrimSpace(el.Content) != "" {
				content := strings.TrimSpace(el.Content)
				payload.CapaianPembelajaran = &content
			}
			return payload
		}
	}
	return payload
}

func shouldDeterministicCPRepair(instruction string, beforeCP, beforeElement *string) bool {
	lower := strings.ToLower(instruction)
	return hasText(beforeElement) && !hasText(beforeCP) && (strings.Contains(lower, "cp") || strings.Contains(lower, "capaian pembelajaran"))
}

func normalizeLookupKey(value string) string {
	return strings.Join(strings.Fields(strings.ToLower(value)), " ")
}
