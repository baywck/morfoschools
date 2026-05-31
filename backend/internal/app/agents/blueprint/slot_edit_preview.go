package blueprint

import "strings"

type SlotEditDiff struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type SlotEditComparable struct {
	CapaianPembelajaran string
	ElemenCP            string
	TujuanPembelajaran  string
	MateriPokok         string
	CognitiveLevel      string
	Difficulty          string
	IndikatorSoal       string
	QuestionType        string
}

func SlotSummaryComparable(slot SlotSummary) SlotEditComparable {
	return SlotEditComparable{CapaianPembelajaran: slot.CapaianPembelajaran, ElemenCP: slot.ElemenCP, TujuanPembelajaran: slot.TujuanPembelajaran, MateriPokok: slot.MateriPokok, CognitiveLevel: slot.CognitiveLevel, Difficulty: slot.Difficulty, IndikatorSoal: slot.IndikatorSoal, QuestionType: slot.QuestionType}
}

func SlotDraftComparable(slot SlotDraft) SlotEditComparable {
	return SlotEditComparable{CapaianPembelajaran: slot.CapaianPembelajaran, ElemenCP: slot.ElemenCP, TujuanPembelajaran: slot.TujuanPembelajaran, MateriPokok: slot.MateriPokok, CognitiveLevel: slot.CognitiveLevel, IndikatorSoal: slot.IndikatorSoal, QuestionType: slot.QuestionType}
}

func BuildSlotEditDiff(before, after SlotEditComparable) []SlotEditDiff {
	fields := []struct {
		key, label string
		before     string
		after      string
	}{
		{"capaianPembelajaran", "Capaian Pembelajaran", before.CapaianPembelajaran, after.CapaianPembelajaran},
		{"elemenCp", "Elemen CP", before.ElemenCP, after.ElemenCP},
		{"tujuanPembelajaran", "Tujuan Pembelajaran", before.TujuanPembelajaran, after.TujuanPembelajaran},
		{"materiPokok", "Materi Pokok", before.MateriPokok, after.MateriPokok},
		{"cognitiveLevel", "Level", before.CognitiveLevel, after.CognitiveLevel},
		{"difficulty", "Kesulitan", before.Difficulty, after.Difficulty},
		{"indikatorSoal", "Indikator Soal", before.IndikatorSoal, after.IndikatorSoal},
		{"questionType", "Bentuk Soal", before.QuestionType, after.QuestionType},
	}
	out := []SlotEditDiff{}
	for _, f := range fields {
		if strings.TrimSpace(f.before) != strings.TrimSpace(f.after) {
			out = append(out, SlotEditDiff{Field: f.key, Label: f.label, Before: f.before, After: f.after})
		}
	}
	return out
}

func RenderSlotEditPreview(diff []SlotEditDiff, warnings []string) string {
	var b strings.Builder
	changed := make([]string, 0, len(diff))
	for _, d := range diff {
		before := truncatePreviewValue(d.Before)
		after := truncatePreviewValue(d.After)
		changed = append(changed, d.Label+": "+before+" → "+after)
	}
	for _, w := range warnings {
		b.WriteString("⚠️ " + w + "\n")
	}
	b.WriteString(strings.Join(changed, " | "))
	return b.String()
}

func truncatePreviewValue(value string) string {
	if len(value) > 40 {
		return value[:37] + "..."
	}
	return value
}
