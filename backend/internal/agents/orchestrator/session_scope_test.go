package orchestrator

import "testing"

func TestExamIDFromScopeKeyCanUseSessionScopeWhenActiveExamMissing(t *testing.T) {
	examID, ok := ExamIDFromScopeKey("exam:148ba6ec-a7ef-4c41-8a31-a4652e36b506")
	if !ok || examID != "148ba6ec-a7ef-4c41-8a31-a4652e36b506" {
		t.Fatalf("unexpected exam scope parse: %q %v", examID, ok)
	}
}
