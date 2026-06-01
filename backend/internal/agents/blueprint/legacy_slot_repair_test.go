package blueprint

import (
	"testing"

	questionsdomain "morfoschools/backend/internal/domain/questions"
)

func TestRepairLegacySlotDrafts(t *testing.T) {
	slots := []questionsdomain.BlueprintSlotDraft{{ElemenCP: "Bilangan"}}
	ctx := CurriculumContext{Elements: []CurriculumElement{{Name: "Bilangan", Content: "Memahami bilangan cacah."}}}

	out := RepairLegacySlotDrafts(slots, ctx)
	if out[0].Position != 1 {
		t.Fatalf("expected repaired position, got %d", out[0].Position)
	}
	if out[0].KelasSemester != "Sesuai exam aktif" {
		t.Fatalf("expected kelasSemester fallback, got %q", out[0].KelasSemester)
	}
	if out[0].CapaianPembelajaran != "Memahami bilangan cacah." {
		t.Fatalf("expected CP hydration, got %q", out[0].CapaianPembelajaran)
	}
	if slots[0].Position != 0 || slots[0].CapaianPembelajaran != "" {
		t.Fatalf("expected input unchanged, got %+v", slots[0])
	}
}
