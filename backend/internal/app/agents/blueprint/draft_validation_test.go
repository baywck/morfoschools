package blueprint

import "testing"

func TestRepairDraftSlotsHydratesCPFromOfficialElement(t *testing.T) {
	ctx := Context{Curriculum: CurriculumContext{Elements: []CurriculumElement{{Name: "Membaca", Content: "CP Membaca resmi"}}}}
	slots := RepairDraftSlots([]SlotDraft{{Position: 1, ElemenCP: "membaca", TujuanPembelajaran: "TP", MateriPokok: "Materi", IndikatorSoal: "Disajikan ..."}}, ctx)
	if slots[0].ElemenCP != "Membaca" || slots[0].CapaianPembelajaran != "CP Membaca resmi" {
		t.Fatalf("slot = %#v", slots[0])
	}
}

func TestValidateDraftSlotsRejectsMissingRequiredFields(t *testing.T) {
	issues := ValidateDraftSlots([]SlotDraft{{Position: 1, ElemenCP: "Membaca"}}, Context{})
	if len(issues) == 0 {
		t.Fatal("expected validation issues")
	}
}

func TestValidateDraftSlotsRejectsInvalidOfficialElement(t *testing.T) {
	ctx := Context{Curriculum: CurriculumContext{Elements: []CurriculumElement{{Name: "Membaca", Content: "CP"}}}}
	issues := ValidateDraftSlots([]SlotDraft{{Position: 1, CapaianPembelajaran: "CP", ElemenCP: "15 diganti", TujuanPembelajaran: "TP", MateriPokok: "Materi", IndikatorSoal: "Disajikan ..."}}, ctx)
	if len(issues) == 0 || issues[0].Field != "elemenCp" {
		t.Fatalf("issues = %#v", issues)
	}
}
