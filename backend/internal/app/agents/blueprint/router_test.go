package blueprint

import "testing"

func TestCanHandleBlueprintRequests(t *testing.T) {
	cases := []struct {
		name string
		req  Request
		want bool
	}{
		{"kisi keyword", Request{Message: "audit kisi-kisi"}, true},
		{"blueprint keyword", Request{Message: "buat blueprint"}, true},
		{"slot on exam", Request{ExamID: "exam-1", Message: "periksa slot 1"}, true},
		{"general", Request{Message: "halo"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanHandle(tc.req); got != tc.want {
				t.Fatalf("CanHandle() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestClassifyBlueprintModes(t *testing.T) {
	cases := []struct {
		message string
		want    Mode
	}{
		{"buatkan 5 slot kisi-kisi", ModeDraft},
		{"audit semua kisi-kisi", ModeAudit},
		{"ajukan proposal slot 1-5", ModeCreateProposal},
		{"simpan draft ini", ModeCreateProposal},
		{"perbaiki slot 7", ModeReviseDraft},
		{"hapus slot 1", ModeDiscuss},
	}
	for _, tc := range cases {
		t.Run(tc.message, func(t *testing.T) {
			if got := Classify(Request{Message: tc.message, ExamID: "exam-1"}); got != tc.want {
				t.Fatalf("Classify() = %s, want %s", got, tc.want)
			}
		})
	}
}
