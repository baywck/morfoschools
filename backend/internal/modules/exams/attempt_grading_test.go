package exams

import "testing"

func pct(v float64) *float64 { return &v }
func str(v string) *string   { return &v }

func choiceQuestion(mode string, correct []string, penalty *float64) *gradedQuestion {
	q := &gradedQuestion{
		ID: "q1", Type: "multiple_choice", Points: 10,
		ScoringMode: mode, WrongPenaltyPct: penalty,
		CorrectOptions: map[string]bool{}, OptionCount: 4,
	}
	for _, id := range correct {
		q.CorrectOptions[id] = true
	}
	return q
}

func TestGradeChoiceScoringModes(t *testing.T) {
	cases := []struct {
		name     string
		mode     string
		correct  []string
		penalty  *float64
		selected []string
		want     float64
	}{
		// correct_all: the selected set must equal the key exactly.
		{"correct_all exact single", "correct_all", []string{"a"}, nil, []string{"a"}, 10},
		{"correct_all wrong single", "correct_all", []string{"a"}, nil, []string{"b"}, 0},
		{"correct_all exact multi", "correct_all", []string{"a", "b"}, nil, []string{"b", "a"}, 10},
		{"correct_all partial multi", "correct_all", []string{"a", "b"}, nil, []string{"a"}, 0},
		{"correct_all superset scores zero", "correct_all", []string{"a"}, nil, []string{"a", "b"}, 0},
		{"correct_all empty", "correct_all", []string{"a"}, nil, nil, 0},

		// correct_one: one right answer is enough, but not alongside a wrong one.
		{"correct_one any correct", "correct_one", []string{"a", "b"}, nil, []string{"b"}, 10},
		{"correct_one with a wrong pick", "correct_one", []string{"a", "b"}, nil, []string{"b", "c"}, 0},
		{"correct_one all wrong", "correct_one", []string{"a"}, nil, []string{"c"}, 0},

		// percentage: proportional to the key, minus a penalty per wrong pick.
		{"percentage half", "percentage", []string{"a", "b"}, nil, []string{"a"}, 5},
		{"percentage full", "percentage", []string{"a", "b"}, nil, []string{"a", "b"}, 10},
		{"percentage penalised", "percentage", []string{"a", "b"}, pct(25), []string{"a", "c"}, 2.5},
		{"percentage floors at zero", "percentage", []string{"a", "b"}, pct(100), []string{"a", "c"}, 0},

		// A duplicated id is one pick, not two — otherwise a replayed autosave
		// could inflate a percentage score past the key.
		{"duplicate ids counted once", "percentage", []string{"a", "b"}, nil, []string{"a", "a"}, 5},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := gradeChoice(choiceQuestion(tc.mode, tc.correct, tc.penalty), tc.selected)
			if got != tc.want {
				t.Fatalf("gradeChoice = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestGradeResponseByQuestionType(t *testing.T) {
	t.Run("essay is never auto graded", func(t *testing.T) {
		q := &gradedQuestion{ID: "q", Type: "essay", Points: 10}
		if _, auto := gradeResponse(q, SavedResponse{Answer: str("jawaban panjang")}); auto {
			t.Fatal("essay must be left for a teacher")
		}
	})

	t.Run("short answer ignores case and spacing", func(t *testing.T) {
		q := &gradedQuestion{ID: "q", Type: "short_answer", Points: 4, CorrectAnswer: str("Ibu Kota Jakarta")}
		score, auto := gradeResponse(q, SavedResponse{Answer: str("  ibu   kota jakarta ")})
		if !auto || score != 4 {
			t.Fatalf("score=%v auto=%v, want 4/true", score, auto)
		}
	})

	t.Run("short answer without a key falls to manual", func(t *testing.T) {
		// Marking every student wrong because the teacher forgot the key
		// would be worse than asking them to grade it.
		q := &gradedQuestion{ID: "q", Type: "short_answer", Points: 4}
		if _, auto := gradeResponse(q, SavedResponse{Answer: str("apa saja")}); auto {
			t.Fatal("missing key must not auto-grade as wrong")
		}
	})

	t.Run("true false without options uses the answer text", func(t *testing.T) {
		q := &gradedQuestion{ID: "q", Type: "true_false", Points: 2, CorrectAnswer: str("true"), CorrectOptions: map[string]bool{}}
		score, auto := gradeResponse(q, SavedResponse{Answer: str("True")})
		if !auto || score != 2 {
			t.Fatalf("score=%v auto=%v, want 2/true", score, auto)
		}
	})

	t.Run("unanswered choice question scores zero", func(t *testing.T) {
		q := choiceQuestion("correct_all", []string{"a"}, nil)
		score, auto := gradeResponse(q, SavedResponse{})
		if !auto || score != 0 {
			t.Fatalf("score=%v auto=%v, want 0/true", score, auto)
		}
	})
}
