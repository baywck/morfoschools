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
		if strings.TrimSpace(out[i].KelasSemester) == "" {
			out[i].KelasSemester = "Sesuai exam aktif"
		}
		if strings.TrimSpace(out[i].CapaianPembelajaran) == "" {
			out[i].CapaianPembelajaran = CPForElement(ctx, out[i].ElemenCP)
		}
	}
	return out
}
