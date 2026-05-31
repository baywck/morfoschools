package app

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

func buildBlueprintSlotAIDiff(before, after slotPayload) []blueprintSlotAIDiff {
	fields := []struct {
		key, label string
		get        func(slotPayload) string
	}{
		{"capaianPembelajaran", "Capaian Pembelajaran", func(p slotPayload) string { return strPtrValue(p.CapaianPembelajaran) }},
		{"elemenCp", "Elemen CP", func(p slotPayload) string { return strPtrValue(p.ElemenCP) }},
		{"tujuanPembelajaran", "Tujuan Pembelajaran", func(p slotPayload) string { return strPtrValue(p.TujuanPembelajaran) }},
		{"materiPokok", "Materi Pokok", func(p slotPayload) string { return strPtrValue(p.MateriPokok) }},
		{"cognitiveLevel", "Level", func(p slotPayload) string { return strPtrValue(p.CognitiveLevel) }},
		{"difficulty", "Kesulitan", func(p slotPayload) string { return strPtrValue(p.Difficulty) }},
		{"indikatorSoal", "Indikator Soal", func(p slotPayload) string { return strPtrValue(p.IndikatorSoal) }},
		{"questionType", "Bentuk Soal", func(p slotPayload) string { return strPtrValue(p.QuestionType) }},
	}
	out := []blueprintSlotAIDiff{}
	for _, f := range fields {
		b, a := f.get(before), f.get(after)
		if strings.TrimSpace(b) != strings.TrimSpace(a) {
			out = append(out, blueprintSlotAIDiff{Field: f.key, Label: f.label, Before: b, After: a})
		}
	}
	return out
}

func strPtrValue(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func buildBlueprintSlotEditPreview(diff []blueprintSlotAIDiff, warnings []string) string {
	var b strings.Builder
	changed := make([]string, 0, len(diff))
	for _, d := range diff {
		label := d.Label
		before := d.Before
		after := d.After
		if len(before) > 40 {
			before = before[:37] + "..."
		}
		if len(after) > 40 {
			after = after[:37] + "..."
		}
		changed = append(changed, label+": "+before+" → "+after)
	}
	for _, w := range warnings {
		b.WriteString("⚠️ " + w + "\n")
	}
	b.WriteString(strings.Join(changed, " | "))
	return b.String()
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
