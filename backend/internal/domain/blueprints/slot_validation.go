package blueprints

import (
	"fmt"
	"strings"

	"morfoschools/backend/internal/domain/questions"
)

type CreateSlotsArgs struct {
	ExamID string
	Slots  []questions.BlueprintSlotDraft
}

func ValidateCreateSlots(args CreateSlotsArgs, existingPositions map[int]bool) map[string]string {
	fields := map[string]string{}
	if len(args.Slots) == 0 {
		fields["slots"] = "Minimal satu slot kisi-kisi wajib dibuat"
	}
	if len(args.Slots) > 100 {
		fields["slots"] = "Maksimal 100 slot dalam satu proposal"
	}
	for i, slot := range args.Slots {
		n := slot.Position
		if n <= 0 {
			n = i + 1
		}
		if existingPositions != nil && existingPositions[n] {
			fields[fmt.Sprintf("slots.%d.position", n)] = "Posisi slot sudah ada; gunakan proposal edit, bukan create"
		}
		if strings.TrimSpace(slot.CapaianPembelajaran) == "" {
			fields[fmt.Sprintf("slots.%d.capaianPembelajaran", n)] = "CP wajib terisi; proposal kisi-kisi tidak boleh menyimpan CP kosong"
		}
		if strings.TrimSpace(slot.ElemenCP) == "" {
			fields[fmt.Sprintf("slots.%d.elemenCp", n)] = "Elemen CP wajib terisi"
		}
		if strings.TrimSpace(slot.TujuanPembelajaran) == "" {
			fields[fmt.Sprintf("slots.%d.tujuanPembelajaran", n)] = "TP wajib terisi"
		}
		if strings.TrimSpace(slot.MateriPokok) == "" {
			fields[fmt.Sprintf("slots.%d.materiPokok", n)] = "Materi wajib terisi"
		}
		if strings.TrimSpace(slot.IndikatorSoal) == "" {
			fields[fmt.Sprintf("slots.%d.indikatorSoal", n)] = "Indikator soal wajib terisi"
		}
		if strings.TrimSpace(slot.CognitiveLevel) == "" {
			fields[fmt.Sprintf("slots.%d.cognitiveLevel", n)] = "Level kognitif wajib terisi"
		}
		if strings.TrimSpace(slot.QuestionType) == "" {
			fields[fmt.Sprintf("slots.%d.questionType", n)] = "Bentuk soal wajib terisi"
		}
		if slot.Points <= 0 {
			fields[fmt.Sprintf("slots.%d.points", n)] = "Poin wajib lebih dari 0"
		}
	}
	return fields
}

func ValidateMerdekaSlotPayload(p SlotPayload) map[string]string {
	errs := map[string]string{}
	if p.CognitiveLevel != nil && strings.TrimSpace(*p.CognitiveLevel) != "" {
		switch strings.TrimSpace(*p.CognitiveLevel) {
		case "C1", "C2", "C3", "C4", "C5", "C6":
		default:
			errs["cognitiveLevel"] = "Must be C1..C6"
		}
	}
	if p.Difficulty != nil && strings.TrimSpace(*p.Difficulty) != "" {
		switch strings.TrimSpace(*p.Difficulty) {
		case "mudah", "sedang", "sulit":
		default:
			errs["difficulty"] = "Must be mudah/sedang/sulit"
		}
	}
	if p.QuestionType != nil && strings.TrimSpace(*p.QuestionType) != "" {
		switch strings.TrimSpace(*p.QuestionType) {
		case "multiple_choice", "true_false", "short_answer", "essay":
		default:
			errs["questionType"] = "Must be multiple_choice/true_false/short_answer/essay"
		}
	}
	if p.Points != nil && *p.Points < 0 {
		errs["points"] = "Must be non-negative"
	}
	if p.Kelas != nil {
		v := strings.TrimSpace(*p.Kelas)
		if v != "" && !isValidGradeLevel(v) {
			errs["kelas"] = "Kelas harus 1-12"
		}
	}
	if p.Semester != nil {
		switch strings.TrimSpace(*p.Semester) {
		case "", "1", "2", "ganjil", "genap", "Ganjil", "Genap":
		default:
			errs["semester"] = "Semester harus 1/2 atau ganjil/genap"
		}
	}
	return errs
}

func isValidGradeLevel(value string) bool {
	switch strings.TrimSpace(value) {
	case "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12":
		return true
	default:
		return false
	}
}

func QualityWarnings(slots []questions.BlueprintSlotDraft, existing []string) []string {
	return append([]string{}, existing...)
}
