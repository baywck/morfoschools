package blueprints

import (
	"fmt"
	"strings"

	"morfoschools/backend/internal/domain/curriculum"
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
	}
	return fields
}

func QualityWarnings(slots []questions.BlueprintSlotDraft, existing []string) []string {
	warnings := append([]string{}, existing...)
	seen := map[string]bool{}
	for _, warning := range warnings {
		seen[warning] = true
	}
	for i, slot := range slots {
		slotNumber := slot.Position
		if slotNumber <= 0 {
			slotNumber = i + 1
		}
		for _, issue := range curriculum.ValidateKurikulumMerdekaBlueprintSlot(curriculum.BlueprintSlot{
			CapaianPembelajaran: slot.CapaianPembelajaran,
			ElemenCP:            slot.ElemenCP,
			TujuanPembelajaran:  slot.TujuanPembelajaran,
			MateriPokok:         slot.MateriPokok,
			CognitiveLevel:      slot.CognitiveLevel,
			IndikatorSoal:       slot.IndikatorSoal,
			QuestionType:        slot.QuestionType,
		}) {
			msg := fmt.Sprintf("Slot %d: %s", slotNumber, issue.Message)
			if !seen[msg] {
				warnings = append(warnings, msg)
				seen[msg] = true
			}
		}
	}
	return warnings
}
