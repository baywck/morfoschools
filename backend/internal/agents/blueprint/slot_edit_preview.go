package blueprint

import domainblueprints "morfoschools/backend/internal/domain/blueprints"

type SlotEditDiff = domainblueprints.SlotEditDiff

type SlotEditComparable = domainblueprints.SlotEditComparable

func SlotSummaryComparable(slot SlotSummary) SlotEditComparable {
	return domainblueprints.SlotSummaryComparable(slot)
}

func SlotDraftComparable(slot SlotDraft) SlotEditComparable {
	return domainblueprints.SlotDraftComparable(slot)
}

func BuildSlotEditDiff(before, after SlotEditComparable) []SlotEditDiff {
	return domainblueprints.BuildSlotEditDiff(before, after)
}

func RenderSlotEditPreview(diff []SlotEditDiff, warnings []string) string {
	return domainblueprints.RenderSlotEditPreview(diff, warnings)
}
