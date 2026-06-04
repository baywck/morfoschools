package blueprints

import "testing"

func strptr(s string) *string { return &s }
func fptr(f float64) *float64 { return &f }

func TestValidateMerdekaKisiKisiPayloadSharedRules(t *testing.T) {
	errs := ValidateMerdekaSlotPayload(SlotPayload{IndikatorSoal: strptr("Peserta didik menganalisis data"), CognitiveLevel: strptr("C7"), Difficulty: strptr("rumit"), QuestionType: strptr("matching"), Kelas: strptr("13"), Semester: strptr("3"), Points: fptr(-1)})
	for _, field := range []string{"indikatorSoal", "cognitiveLevel", "difficulty", "questionType", "kelas", "semester", "points"} {
		if errs[field] == "" {
			t.Fatalf("expected %s validation error, got %#v", field, errs)
		}
	}
}
