package blueprints

import "time"

type SlotSummary struct {
	ID                  string
	Position            int
	ElemenCP            string
	CapaianPembelajaran string
	TujuanPembelajaran  string
	MateriPokok         string
	CognitiveLevel      string
	Difficulty          string
	IndikatorSoal       string
	QuestionType        string
	Connected           bool
}

type SlotDraft struct {
	Position            int       `json:"position"`
	CapaianPembelajaran string    `json:"capaianPembelajaran"`
	ElemenCP            string    `json:"elemenCp"`
	TujuanPembelajaran  string    `json:"tujuanPembelajaran"`
	MateriPokok         string    `json:"materiPokok"`
	CognitiveLevel      string    `json:"cognitiveLevel"`
	IndikatorSoal       string    `json:"indikatorSoal"`
	QuestionType        string    `json:"questionType"`
	Points              float64   `json:"points"`
	CreatedAt           time.Time `json:"createdAt,omitempty"`
}

func SlotSummaryComparable(slot SlotSummary) SlotEditComparable {
	return SlotEditComparable{CapaianPembelajaran: slot.CapaianPembelajaran, ElemenCP: slot.ElemenCP, TujuanPembelajaran: slot.TujuanPembelajaran, MateriPokok: slot.MateriPokok, CognitiveLevel: slot.CognitiveLevel, Difficulty: slot.Difficulty, IndikatorSoal: slot.IndikatorSoal, QuestionType: slot.QuestionType}
}

func SlotDraftComparable(slot SlotDraft) SlotEditComparable {
	return SlotEditComparable{CapaianPembelajaran: slot.CapaianPembelajaran, ElemenCP: slot.ElemenCP, TujuanPembelajaran: slot.TujuanPembelajaran, MateriPokok: slot.MateriPokok, CognitiveLevel: slot.CognitiveLevel, IndikatorSoal: slot.IndikatorSoal, QuestionType: slot.QuestionType}
}
