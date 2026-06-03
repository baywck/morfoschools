package app

import (
	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

func buildBlueprintSlotAIDiff(before, after slotPayload) []blueprintSlotAIDiff {
	diff := blueprint.BuildSlotEditDiff(slotPayloadComparable(before), slotPayloadComparable(after))
	out := make([]blueprintSlotAIDiff, 0, len(diff))
	for _, item := range diff {
		out = append(out, blueprintSlotAIDiff{Field: item.Field, Label: item.Label, Before: item.Before, After: item.After})
	}
	return out
}

func slotPayloadComparable(p slotPayload) blueprint.SlotEditComparable {
	return blueprint.SlotEditComparable{
		CapaianPembelajaran: orchestrator.StringPtrValue(p.CapaianPembelajaran),
		ElemenCP:            orchestrator.StringPtrValue(p.ElemenCP),
		TujuanPembelajaran:  orchestrator.StringPtrValue(p.TujuanPembelajaran),
		MateriPokok:         orchestrator.StringPtrValue(p.MateriPokok),
		CognitiveLevel:      orchestrator.StringPtrValue(p.CognitiveLevel),
		Difficulty:          orchestrator.StringPtrValue(p.Difficulty),
		IndikatorSoal:       orchestrator.StringPtrValue(p.IndikatorSoal),
		QuestionType:        orchestrator.StringPtrValue(p.QuestionType),
	}
}

func buildBlueprintSlotEditPreview(diff []blueprintSlotAIDiff, warnings []string) string {
	items := make([]blueprint.SlotEditDiff, 0, len(diff))
	for _, item := range diff {
		items = append(items, blueprint.SlotEditDiff{Field: item.Field, Label: item.Label, Before: item.Before, After: item.After})
	}
	return blueprint.RenderSlotEditPreview(items, warnings)
}
