package exams

import (
	"encoding/json"
	"strings"
	"testing"
)

func keyedRows() []paperSourceRow {
	group := "group-1"
	title, body := "Bacaan", "Isi stimulus"
	return []paperSourceRow{
		{
			QuestionID: "11111111-1111-1111-1111-111111111111",
			SectionID:  "sec-1", SectionTitle: "Bagian A", SectionOrder: 0,
			GroupID: &group, StimulusTitle: &title, StimulusBody: &body,
			QuestionType: "multiple_choice", Content: "Apa ibu kota Indonesia?",
			Points: 5, CorrectCount: 1, SortOrder: 0,
			Options: []PaperOption{{ID: "o1", Content: "Jakarta"}, {ID: "o2", Content: "Bandung"}},
		},
		{
			QuestionID: "22222222-2222-2222-2222-222222222222",
			SectionID:  "sec-1", SectionTitle: "Bagian A", SectionOrder: 0,
			GroupID: &group, StimulusTitle: &title, StimulusBody: &body,
			QuestionType: "essay", Content: "Jelaskan alasanmu.",
			Points: 10, SortOrder: 1,
		},
		{
			QuestionID: "33333333-3333-3333-3333-333333333333",
			SectionID:  "sec-2", SectionTitle: "Bagian B", SectionOrder: 1,
			QuestionType: "short_answer", Content: "Sebutkan satu contoh.",
			Points: 5, SortOrder: 0,
		},
	}
}

// The paper is sent to the browser of the student being examined. Any answer
// key reaching it defeats the entire feature, so this asserts on the wire
// format rather than on struct fields — a future field added to PaperQuestion
// would be caught here.
func TestPaperNeverLeaksAnswerKey(t *testing.T) {
	paper := buildPaper(keyedRows(), ExamPolicy{}, "attempt-abc")
	encoded, err := json.Marshal(paper)
	if err != nil {
		t.Fatalf("marshal paper: %v", err)
	}
	for _, forbidden := range []string{"isCorrect", "is_correct", "correctAnswer", "correct_answer", "explanation", "pointsWeight", "rubric"} {
		if strings.Contains(string(encoded), forbidden) {
			t.Fatalf("paper leaked %q: %s", forbidden, encoded)
		}
	}
}

func TestPaperNumbersEveryQuestionOnce(t *testing.T) {
	paper := buildPaper(keyedRows(), ExamPolicy{}, "attempt-abc")
	if paper.QuestionCount != 3 {
		t.Fatalf("QuestionCount = %d, want 3", paper.QuestionCount)
	}
	if paper.TotalPoints != 20 {
		t.Fatalf("TotalPoints = %v, want 20", paper.TotalPoints)
	}
	seen := map[int]bool{}
	for _, s := range paper.Sections {
		for _, g := range s.Groups {
			for _, q := range g.Questions {
				if seen[q.Number] {
					t.Fatalf("number %d used twice", q.Number)
				}
				seen[q.Number] = true
			}
		}
	}
	for n := 1; n <= 3; n++ {
		if !seen[n] {
			t.Fatalf("number %d missing", n)
		}
	}
}

// A stimulus and the questions that read from it must stay together, and the
// order must be stable across reloads of the same attempt.
func TestPaperShuffleIsDeterministicAndKeepsGroupsIntact(t *testing.T) {
	policy := ExamPolicy{ShuffleQuestions: true, ShuffleOptions: true}

	first := buildPaper(keyedRows(), policy, "attempt-abc")
	again := buildPaper(keyedRows(), policy, "attempt-abc")
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(again)
	if string(a) != string(b) {
		t.Fatal("same attempt id must reproduce the same paper")
	}

	other := buildPaper(keyedRows(), policy, "attempt-xyz")
	if len(other.Sections) != len(first.Sections) {
		t.Fatal("shuffling must not drop sections")
	}

	// Both grouped questions belong to the same stimulus group in every paper.
	for _, p := range []Paper{first, again, other} {
		for _, s := range p.Sections {
			for _, g := range s.Groups {
				if g.StimulusTitle == nil {
					continue
				}
				if len(g.Questions) != 2 {
					t.Fatalf("stimulus group split apart: %d questions", len(g.Questions))
				}
			}
		}
	}
}
