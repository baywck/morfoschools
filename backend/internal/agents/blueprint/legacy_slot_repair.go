package blueprint

import (
	"strings"

	questionsdomain "morfoschools/backend/internal/domain/questions"
)

func RepairLegacySlotDrafts(slots []questionsdomain.BlueprintSlotDraft, ctx CurriculumContext) []questionsdomain.BlueprintSlotDraft {
	out := make([]questionsdomain.BlueprintSlotDraft, len(slots))
	copy(out, slots)
	for i := range out {
		if out[i].Position <= 0 {
			out[i].Position = i + 1
		}
		out[i].KelasSemester = strings.TrimSpace(out[i].KelasSemester)
		out[i].CapaianPembelajaran = strings.TrimSpace(out[i].CapaianPembelajaran)
	}
	return out
}
