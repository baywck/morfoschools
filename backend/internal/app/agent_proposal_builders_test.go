package app

import "testing"

func TestSelectApprovedBlueprintDraftSlotsFiltersMentionedPositions(t *testing.T) {
	draft := agentBlueprintDraftMemo{Slots: []agentBlueprintSlotDraft{{Position: 1}, {Position: 2}, {Position: 3}, {Position: 4}}}
	slots := selectApprovedBlueprintDraftSlots(draft, "ajukan proposal slot 2, 4")
	if len(slots) != 2 || slots[0].Position != 2 || slots[1].Position != 4 {
		t.Fatalf("slots = %#v", slots)
	}
}

func TestSelectApprovedBlueprintDraftSlotsUsesAllWhenNoPositionMentioned(t *testing.T) {
	draft := agentBlueprintDraftMemo{Slots: []agentBlueprintSlotDraft{{Position: 1}, {Position: 2}}}
	slots := selectApprovedBlueprintDraftSlots(draft, "simpan draft ini")
	if len(slots) != 2 {
		t.Fatalf("len(slots) = %d, want 2", len(slots))
	}
}
