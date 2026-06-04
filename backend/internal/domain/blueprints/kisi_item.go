package blueprints

import (
	"fmt"
	"strings"
)

type AutoKisiItem struct {
	CompetencyCode        string
	CompetencyDescription string
	Materi                string
	Indikator             string
	CognitiveLevel        string
	Difficulty            string
	QuestionType          string
	Points                float64
}

func KisiItemFromQuestionMap(questionID string, qm map[string]any, pos int) AutoKisiItem {
	_ = questionID
	get := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := qm[k]; ok {
				if s := strings.TrimSpace(fmt.Sprint(v)); s != "" && s != "<nil>" {
					return s
				}
			}
		}
		return ""
	}
	materi := get("materi", "topic")
	if materi == "" {
		materi = "Topik sesuai konteks soal"
	}
	indikator := get("indikator", "indicator")
	if indikator == "" {
		indikator = "Menganalisis informasi kontekstual pada soal untuk menentukan jawaban yang tepat"
	}
	qtype := get("questionType")
	if qtype == "" {
		qtype = "multiple_choice"
	}
	points := 1.0
	if v, ok := qm["points"].(float64); ok && v > 0 {
		points = v
	}
	code := get("competencyCode")
	if code == "" {
		code = fmt.Sprintf("KOMP-%03d", pos+1)
	}
	desc := get("competencyDescription")
	code, desc, materi, indikator = NormalizeKisiKisiFields(code, desc, materi, indikator)
	if desc == "" {
		desc = SynthesizeCompetencyDescription(materi, indikator)
	}
	cog := get("cognitiveLevel")
	if cog == "" {
		cog = "C3"
	}
	diff := get("difficulty")
	if diff == "" {
		diff = "sedang"
	}
	return AutoKisiItem{code, desc, materi, indikator, cog, diff, qtype, points}
}

func HasKOMPPrefix(s string) bool {
	return strings.HasPrefix(s, "KOMP-")
}

func NormalizeKisiKisiFields(code, desc, materi, indikator string) (string, string, string, string) {
	code = strings.TrimSpace(code)
	desc = strings.TrimSpace(desc)
	materi = StripKDLabelFromMateri(strings.TrimSpace(materi))
	indikator = strings.TrimSpace(indikator)
	if desc == "" || NormalizedKisiText(desc) == NormalizedKisiText(materi) || LooksLikeGenericCompetencyDescription(desc, materi) {
		desc = SynthesizeCompetencyDescription(materi, indikator)
	}
	if NormalizedKisiText(desc) == NormalizedKisiText(materi) {
		desc = "Menganalisis konsep dan penerapan " + materi
	}
	return code, desc, materi, indikator
}

func StripKDLabelFromMateri(s string) string {
	s = strings.TrimSpace(s)
	lower := strings.ToLower(s)
	for _, prefix := range []string{"kd ", "kd.", "kompetensi dasar "} {
		if strings.HasPrefix(lower, prefix) {
			rest := strings.TrimSpace(s[len(prefix):])
			parts := strings.Fields(rest)
			if len(parts) > 1 && strings.ContainsAny(parts[0], ".0123456789") {
				return strings.TrimSpace(strings.TrimPrefix(rest, parts[0]))
			}
		}
	}
	return s
}

func NormalizedKisiText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

func LooksLikeGenericCompetencyDescription(desc, materi string) bool {
	d := NormalizedKisiText(desc)
	m := NormalizedKisiText(materi)
	if strings.Contains(d, "memahami dan menerapkan konsep") && strings.Contains(d, "sesuai kompetensi") {
		return true
	}
	return m != "" && strings.Contains(d, "memahami dan menerapkan konsep "+m+" sesuai kompetensi")
}

func SynthesizeCompetencyDescription(materi, indikator string) string {
	materi = strings.TrimSpace(materi)
	indikator = strings.TrimSpace(indikator)
	if indikator != "" {
		return strings.TrimSuffix(indikator, ".")
	}
	if materi == "" {
		return "Menganalisis kompetensi yang diukur dari butir soal"
	}
	return "Menganalisis konsep dan penerapan " + materi
}

type SlotMetadata struct {
	CPElementID         *string
	CapaianPembelajaran *string
	ElemenCP            *string
	TujuanPembelajaran  *string
	MateriPokok         *string
	Kelas               *string
	Semester            *string
	IndikatorSoal       *string
	CognitiveLevel      *string
	Difficulty          *string
}

func HasSlotPayloadMetadata(p SlotPayload) bool {
	return HasSlotMetadata(SlotMetadata{
		CPElementID:         p.CPElementID,
		CapaianPembelajaran: p.CapaianPembelajaran,
		ElemenCP:            p.ElemenCP,
		TujuanPembelajaran:  p.TujuanPembelajaran,
		MateriPokok:         p.MateriPokok,
		Kelas:               p.Kelas,
		Semester:            p.Semester,
		IndikatorSoal:       p.IndikatorSoal,
		CognitiveLevel:      p.CognitiveLevel,
		Difficulty:          p.Difficulty,
	})
}

func HasSlotMetadata(p SlotMetadata) bool {
	if p.CPElementID != nil || p.CapaianPembelajaran != nil || p.ElemenCP != nil || p.TujuanPembelajaran != nil {
		return true
	}
	if p.MateriPokok != nil || p.Kelas != nil || p.Semester != nil || p.IndikatorSoal != nil {
		return true
	}
	if p.CognitiveLevel != nil || p.Difficulty != nil {
		return true
	}
	return false
}
