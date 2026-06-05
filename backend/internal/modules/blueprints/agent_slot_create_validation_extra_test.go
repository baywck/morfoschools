package blueprints

import (
	"testing"

	questionsdomain "morfoschools/backend/internal/domain/questions"
)

func TestValidateAgentCreateBlueprintSlotsDoesNotBlockPedagogicalIssues(t *testing.T) {
	fields := ValidateAgentCreateBlueprintSlots(t.Context(), nil, "tenant-1", "", []questionsdomain.BlueprintSlotDraft{{CapaianPembelajaran: "KD 3.1 contoh lama", ElemenCP: "Pancasila", TujuanPembelajaran: "Menganalisis nilai Pancasila", MateriPokok: "Nilai Pancasila", CognitiveLevel: "C4", IndikatorSoal: "Peserta didik dapat menganalisis nilai Pancasila", QuestionType: "multiple_choice"}})
	if _, ok := fields["slots.0"]; ok {
		t.Fatalf("pedagogical/curriculum issues must be warnings, not proposal blockers: %#v", fields)
	}
}

func TestAppendBlueprintSlotQualityWarningsDoesNotJudgePedagogy(t *testing.T) {
	args := AppendAgentCreateBlueprintSlotQualityWarnings(AgentCreateBlueprintSlotsPreviewInput{Slots: []questionsdomain.BlueprintSlotDraft{{Position: 21, CapaianPembelajaran: "KD 3.1 contoh lama", ElemenCP: "Pancasila", TujuanPembelajaran: "Menganalisis nilai Pancasila", MateriPokok: "Nilai Pancasila", CognitiveLevel: "C4", IndikatorSoal: "Peserta didik dapat menganalisis nilai Pancasila", QuestionType: "multiple_choice"}}})
	if len(args.Warnings) != 0 {
		t.Fatalf("backend must not judge pedagogical/curriculum quality as warnings: %#v", args.Warnings)
	}
}
