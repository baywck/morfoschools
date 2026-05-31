package app

import (
	"context"
	"fmt"
	"strings"
)

func (a *App) validateAgentCreateBlueprintSlotsArgs(ctx context.Context, tenantID, userID string, args agentCreateBlueprintSlotsArgs) map[string]string {
	fields := map[string]string{}
	if strings.TrimSpace(args.ExamID) == "" {
		fields["examId"] = "Exam aktif wajib tersedia"
	} else if !a.agentCanWriteExam(ctx, tenantID, userID, args.ExamID) {
		fields["examId"] = "Anda tidak punya akses tulis ke exam ini"
	}
	if len(args.Slots) == 0 {
		fields["slots"] = "Minimal satu slot kisi-kisi wajib dibuat"
	}
	if len(args.Slots) > 100 {
		fields["slots"] = "Maksimal 100 slot dalam satu proposal"
	}
	existingPositions := map[int]bool{}
	if strings.TrimSpace(args.ExamID) != "" {
		rows, err := a.db.QueryContext(ctx, `
			SELECT s.position
			  FROM exam_blueprint_slots s
			  JOIN exam_blueprints b ON b.id=s.exam_blueprint_id
			 WHERE b.tenant_id=$1 AND b.exam_id=$2`, tenantID, args.ExamID)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var position int
				if rows.Scan(&position) == nil && position > 0 {
					existingPositions[position] = true
				}
			}
		}
	}
	for i, slot := range args.Slots {
		n := slot.Position
		if n <= 0 {
			n = i + 1
		}
		if existingPositions[n] {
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

func appendBlueprintSlotQualityWarnings(args agentCreateBlueprintSlotsArgs) agentCreateBlueprintSlotsArgs {
	seen := map[string]bool{}
	for _, warning := range args.Warnings {
		seen[warning] = true
	}
	for i, slot := range args.Slots {
		slotNumber := slot.Position
		if slotNumber <= 0 {
			slotNumber = i + 1
		}
		for _, issue := range validateKurikulumMerdekaBlueprintSlot(slot) {
			msg := fmt.Sprintf("Slot %d: %s", slotNumber, issue.Message)
			if !seen[msg] {
				args.Warnings = append(args.Warnings, msg)
				seen[msg] = true
			}
		}
	}
	return args
}
