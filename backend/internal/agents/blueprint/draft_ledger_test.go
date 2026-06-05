package blueprint

import (
	"testing"
	"time"
)

func TestDraftLedgerLatestAndSelectSlots(t *testing.T) {
	now := time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC)
	entry := NewDraftEntry("session-1", "exam-1", []SlotDraft{{Position: 1}, {Position: 2}, {Position: 3}}, DraftSourceAssistant, now)
	ledger := AppendDraftEntry(DraftLedger{}, entry, 12)
	latest, ok := LatestActiveDraft(ledger)
	if !ok {
		t.Fatal("latest active draft not found")
	}
	selected := SelectSlots(latest, []int{3, 1})
	if len(selected) != 2 || selected[0].Position != 1 || selected[1].Position != 3 {
		t.Fatalf("selected = %#v", selected)
	}
}

func TestNewDraftEntryNormalizesPositionOnly(t *testing.T) {
	entry := NewDraftEntry("session-1", "exam-1", []SlotDraft{{}}, DraftSourceAssistant, time.Now().UTC())
	if entry.Slots[0].Position != 1 {
		t.Fatalf("position = %d, want 1", entry.Slots[0].Position)
	}
	if entry.Slots[0].QuestionType != "" {
		t.Fatalf("backend must not invent questionType, got %q", entry.Slots[0].QuestionType)
	}
	if entry.Slots[0].Points != 0 {
		t.Fatalf("backend must not invent points, got %v", entry.Slots[0].Points)
	}
}
