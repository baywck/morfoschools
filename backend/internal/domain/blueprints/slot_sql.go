package blueprints

import (
	"strconv"
	"strings"
)

type SlotPayload struct {
	Position              *int
	CompetencyID          *string
	CompetencyCode        *string
	CompetencyDescription *string
	Materi                *string
	Indikator             *string
	CognitiveLevel        *string
	Difficulty            *string
	QuestionType          *string
	Points                *float64
	StimulusID            *string
	CPElementID           *string
	CapaianPembelajaran   *string
	ElemenCP              *string
	TujuanPembelajaran    *string
	MateriPokok           *string
	Kelas                 *string
	Semester              *string
	IndikatorSoal         *string
}

func MergeSlotPayload(current, patch SlotPayload) SlotPayload {
	merged := current
	if patch.Position != nil {
		merged.Position = patch.Position
	}
	if patch.CompetencyID != nil {
		merged.CompetencyID = patch.CompetencyID
	}
	if patch.CompetencyCode != nil {
		merged.CompetencyCode = patch.CompetencyCode
	}
	if patch.CompetencyDescription != nil {
		merged.CompetencyDescription = patch.CompetencyDescription
	}
	if patch.Materi != nil {
		merged.Materi = patch.Materi
	}
	if patch.Indikator != nil {
		merged.Indikator = patch.Indikator
	}
	if patch.CognitiveLevel != nil {
		merged.CognitiveLevel = patch.CognitiveLevel
	}
	if patch.Difficulty != nil {
		merged.Difficulty = patch.Difficulty
	}
	if patch.QuestionType != nil {
		merged.QuestionType = patch.QuestionType
	}
	if patch.Points != nil {
		merged.Points = patch.Points
	}
	if patch.StimulusID != nil {
		merged.StimulusID = patch.StimulusID
	}
	if patch.CPElementID != nil {
		merged.CPElementID = patch.CPElementID
	}
	if patch.CapaianPembelajaran != nil {
		merged.CapaianPembelajaran = patch.CapaianPembelajaran
	}
	if patch.ElemenCP != nil {
		merged.ElemenCP = patch.ElemenCP
	}
	if patch.TujuanPembelajaran != nil {
		merged.TujuanPembelajaran = patch.TujuanPembelajaran
	}
	if patch.MateriPokok != nil {
		merged.MateriPokok = patch.MateriPokok
	}
	if patch.Kelas != nil {
		merged.Kelas = patch.Kelas
	}
	if patch.Semester != nil {
		merged.Semester = patch.Semester
	}
	if patch.IndikatorSoal != nil {
		merged.IndikatorSoal = patch.IndikatorSoal
	}
	return merged
}

func BuildSlotInsertSQL(table, parentCol, parentID string, position int, p SlotPayload) (string, []any) {
	cols := []string{parentCol, "position", "points"}
	vals := []string{"$1", "$2", "$3"}
	args := []any{parentID, position, defaultFloat(p.Points, 1)}
	idx := 4
	addOpt := func(col string, val any) {
		cols = append(cols, col)
		vals = append(vals, "$"+strconv.Itoa(idx))
		args = append(args, val)
		idx++
	}
	if p.CompetencyID != nil && *p.CompetencyID != "" {
		addOpt("competency_id", *p.CompetencyID)
	}
	if p.CompetencyCode != nil {
		addOpt("competency_code", *p.CompetencyCode)
	}
	if p.CompetencyDescription != nil {
		addOpt("competency_description", *p.CompetencyDescription)
	}
	if p.Materi != nil {
		addOpt("materi", *p.Materi)
	}
	if p.Indikator != nil {
		addOpt("indikator", *p.Indikator)
	}
	if p.CognitiveLevel != nil && *p.CognitiveLevel != "" {
		addOpt("cognitive_level", *p.CognitiveLevel)
	}
	if p.Difficulty != nil && *p.Difficulty != "" {
		addOpt("difficulty", *p.Difficulty)
	}
	if p.QuestionType != nil && *p.QuestionType != "" {
		addOpt("question_type", *p.QuestionType)
	}
	if p.StimulusID != nil && *p.StimulusID != "" {
		addOpt("stimulus_id", *p.StimulusID)
	}
	if p.CPElementID != nil && *p.CPElementID != "" {
		addOpt("cp_element_id", *p.CPElementID)
	}
	if p.CapaianPembelajaran != nil {
		addOpt("capaian_pembelajaran", *p.CapaianPembelajaran)
	}
	if p.ElemenCP != nil {
		addOpt("elemen_cp", *p.ElemenCP)
	}
	if p.TujuanPembelajaran != nil {
		addOpt("tujuan_pembelajaran", *p.TujuanPembelajaran)
	}
	if p.MateriPokok != nil {
		addOpt("materi_pokok", *p.MateriPokok)
	}
	if p.Kelas != nil {
		addOpt("kelas", *p.Kelas)
	}
	if p.Semester != nil {
		addOpt("semester", *p.Semester)
	}
	if p.IndikatorSoal != nil {
		addOpt("indikator_soal", *p.IndikatorSoal)
	}
	q := "INSERT INTO " + table + " (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(vals, ", ") + ") RETURNING id::text"
	return q, args
}

func BuildSlotUpdateSQL(table, slotID string, p SlotPayload) (string, []any) {
	parts := []string{}
	args := []any{}
	idx := 1
	add := func(col string, val any) {
		parts = append(parts, col+" = $"+strconv.Itoa(idx))
		args = append(args, val)
		idx++
	}
	addOptStr := func(col string, val *string) {
		if val == nil {
			return
		}
		if *val == "" {
			parts = append(parts, col+" = NULL")
		} else {
			add(col, *val)
		}
	}
	if p.Position != nil {
		add("position", *p.Position)
	}
	addOptStr("competency_id", p.CompetencyID)
	addOptStr("competency_code", p.CompetencyCode)
	addOptStr("competency_description", p.CompetencyDescription)
	addOptStr("materi", p.Materi)
	addOptStr("indikator", p.Indikator)
	addOptStr("cognitive_level", p.CognitiveLevel)
	addOptStr("difficulty", p.Difficulty)
	addOptStr("question_type", p.QuestionType)
	addOptStr("stimulus_id", p.StimulusID)
	addOptStr("cp_element_id", p.CPElementID)
	addOptStr("capaian_pembelajaran", p.CapaianPembelajaran)
	addOptStr("elemen_cp", p.ElemenCP)
	addOptStr("tujuan_pembelajaran", p.TujuanPembelajaran)
	addOptStr("materi_pokok", p.MateriPokok)
	addOptStr("kelas", p.Kelas)
	addOptStr("semester", p.Semester)
	addOptStr("indikator_soal", p.IndikatorSoal)
	if p.Points != nil {
		add("points", *p.Points)
	}
	if len(parts) == 0 && len(args) == 0 {
		return "", nil
	}
	q := "UPDATE " + table + " SET " + strings.Join(parts, ", ") + " WHERE id = $" + strconv.Itoa(idx)
	args = append(args, slotID)
	return q, args
}

func defaultFloat(p *float64, d float64) float64 {
	if p == nil {
		return d
	}
	return *p
}
