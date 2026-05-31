package app

import (
	"context"
	"database/sql"
	"fmt"

	blueprint "morfoschools/backend/internal/app/agents/blueprint"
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
	var sort sql.NullInt64
	err := a.db.QueryRowContext(ctx, `SELECT sort_order FROM exam_questions WHERE blueprint_slot_id=$1 LIMIT 1`, slotID).Scan(&sort)
	if err == nil {
		if sort.Valid {
			return []string{fmt.Sprintf("Slot ini terhubung ke soal nomor %d. Soal perlu ditinjau ulang setelah perubahan.", sort.Int64+1)}
		}
		return []string{"Slot ini terhubung ke soal. Soal perlu ditinjau ulang setelah perubahan."}
	}
	return nil
}
