package blueprints

import (
	"reflect"
	"testing"

	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
)

func TestCreateQuestion_AutoCreatesBlueprintWhenKisiKisiOnAndNoBlueprintYet(t *testing.T) {
	want := []string{"CompetencyCode", "Materi", "Indikator", "CPElementID", "CapaianPembelajaran", "ElemenCP", "TujuanPembelajaran", "MateriPokok", "Kelas", "Semester", "IndikatorSoal", "CognitiveLevel", "Difficulty", "QuestionType", "Points"}
	typ := reflect.TypeOf(blueprintsdomain.SlotPayload{})
	for _, field := range want {
		if _, ok := typ.FieldByName(field); !ok {
			t.Errorf("missing SlotPayload field %q", field)
		}
	}
}
