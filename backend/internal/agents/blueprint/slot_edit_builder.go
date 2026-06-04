package blueprint

func NewSlotEdit(slotID string, before SlotSummary, after SlotDraft, diff []SlotEditDiff) SlotEdit {
	return SlotEdit{SlotID: slotID, Before: before, After: after, Diff: diff}
}

func SlotEditsFromSlots(slots []SlotSummary, build func(SlotSummary) (SlotEdit, error)) ([]SlotEdit, error) {
	edits := make([]SlotEdit, 0, len(slots))
	for _, slot := range slots {
		edit, err := build(slot)
		if err != nil {
			return nil, err
		}
		edits = append(edits, edit)
	}
	return edits, nil
}
