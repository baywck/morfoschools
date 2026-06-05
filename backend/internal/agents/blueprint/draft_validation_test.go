package blueprint

import "testing"

func TestRepairDraftSlotsDoesNotHydrateCPFromOfficialElement(t *testing.T) {
	ctx := Context{Curriculum: CurriculumContext{Elements: []CurriculumElement{{Name: "Membaca", Content: "CP Membaca resmi"}}}}
	slots := RepairDraftSlots([]SlotDraft{{Position: 1, ElemenCP: " membaca ", TujuanPembelajaran: " TP ", MateriPokok: " Materi ", IndikatorSoal: " Disajikan ... "}}, ctx)
	if slots[0].ElemenCP != "membaca" || slots[0].CapaianPembelajaran != "" {
		t.Fatalf("backend must trim only, not invent/hydrate CP: %#v", slots[0])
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
	issues := ValidateDraftSlots([]SlotDraft{{Position: 1, CapaianPembelajaran: "CP", ElemenCP: "15 diganti", TujuanPembelajaran: "Peserta didik dapat menganalisis teks berdasarkan kriteria dengan tepat.", MateriPokok: "Materi", CognitiveLevel: "C4", IndikatorSoal: "Disajikan teks, peserta didik dapat menganalisis isi teks.", QuestionType: "multiple_choice", Points: 1}}, ctx)
	found := false
	for _, issue := range issues {
		if issue.Field == "elemenCp" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected elemenCp issue, got %#v", issues)
	}
}
