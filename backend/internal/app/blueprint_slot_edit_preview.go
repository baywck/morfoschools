package app

import (
	"context"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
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
		CapaianPembelajaran: strPtrValue(p.CapaianPembelajaran),
		ElemenCP:            strPtrValue(p.ElemenCP),
		TujuanPembelajaran:  strPtrValue(p.TujuanPembelajaran),
		MateriPokok:         strPtrValue(p.MateriPokok),
		CognitiveLevel:      strPtrValue(p.CognitiveLevel),
		Difficulty:          strPtrValue(p.Difficulty),
		IndikatorSoal:       strPtrValue(p.IndikatorSoal),
		QuestionType:        strPtrValue(p.QuestionType),
	}
}

func strPtrValue(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func buildBlueprintSlotEditPreview(diff []blueprintSlotAIDiff, warnings []string) string {
	items := make([]blueprint.SlotEditDiff, 0, len(diff))
	for _, item := range diff {
		items = append(items, blueprint.SlotEditDiff{Field: item.Field, Label: item.Label, Before: item.Before, After: item.After})
	}
	return blueprint.RenderSlotEditPreview(items, warnings)
}

func (a *App) blueprintSlotEditWarnings(ctx context.Context, slotID string) []string {
	return blueprintsmodule.BlueprintSlotEditWarnings(ctx, a.db, slotID)
}
