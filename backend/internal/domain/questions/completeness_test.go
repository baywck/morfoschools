package questions

import "testing"

func TestContentComplete(t *testing.T) {
	cases := []struct {
		name string
		in   ContentInput
		want bool
	}{
		{"blank content", ContentInput{QuestionType: "multiple_choice", Content: "  ", OptionCount: 4, CorrectCount: 1}, false},
		{"mc valid", ContentInput{QuestionType: "multiple_choice", Content: "2+2?", OptionCount: 4, CorrectCount: 1}, true},
		{"mc too few options", ContentInput{QuestionType: "multiple_choice", Content: "2+2?", OptionCount: 1, CorrectCount: 1}, false},
		{"mc no correct", ContentInput{QuestionType: "multiple_choice", Content: "2+2?", OptionCount: 4, CorrectCount: 0}, false},
		{"mc two correct", ContentInput{QuestionType: "multiple_choice", Content: "2+2?", OptionCount: 4, CorrectCount: 2}, false},
		{"tf valid", ContentInput{QuestionType: "true_false", Content: "Bumi bulat?", OptionCount: 2, CorrectCount: 1}, true},
		{"tf wrong option count", ContentInput{QuestionType: "true_false", Content: "Bumi bulat?", OptionCount: 3, CorrectCount: 1}, false},
		{"essay content only", ContentInput{QuestionType: "essay", Content: "Jelaskan.", OptionCount: 0, CorrectCount: 0}, true},
		{"short answer content only", ContentInput{QuestionType: "short_answer", Content: "Ibukota?", OptionCount: 0, CorrectCount: 0}, true},
		{"spec-only row not complete", ContentInput{QuestionType: "multiple_choice", Content: "", OptionCount: 0, CorrectCount: 0}, false},
		{"unknown type", ContentInput{QuestionType: "matching", Content: "x", OptionCount: 2, CorrectCount: 1}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ContentComplete(c.in); got != c.want {
				t.Fatalf("ContentComplete(%+v) = %v, want %v", c.in, got, c.want)
			}
		})
	}
}

func TestSpecComplete(t *testing.T) {
	full := SpecInput{ElemenCP: "Bilangan", IndikatorSoal: "Menghitung ...", CognitiveLevel: "C2"}
	if !SpecComplete(full) {
		t.Fatalf("expected full spec to be complete")
	}
	// Tujuan pembelajaran may substitute for elemen, indikator narrative for soal.
	alt := SpecInput{TujuanPembelajaran: "Peserta didik dapat ...", Indikator: "Disajikan ...", CognitiveLevel: "C3"}
	if !SpecComplete(alt) {
		t.Fatalf("expected alt spec to be complete")
	}
	if SpecComplete(SpecInput{IndikatorSoal: "x", CognitiveLevel: "C1"}) {
		t.Fatalf("missing CP reference should be incomplete")
	}
	if SpecComplete(SpecInput{ElemenCP: "Bilangan", CognitiveLevel: "C1"}) {
		t.Fatalf("missing indicator should be incomplete")
	}
	if SpecComplete(SpecInput{ElemenCP: "Bilangan", IndikatorSoal: "x"}) {
		t.Fatalf("missing cognitive level should be incomplete")
	}
	if SpecComplete(SpecInput{}) {
		t.Fatalf("empty spec should be incomplete")
	}
}
