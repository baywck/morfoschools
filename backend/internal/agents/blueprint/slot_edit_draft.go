package blueprint

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
)

type SlotEditCompleter func(ctx context.Context, systemPrompt, userMessage string) (string, error)

type GenerateSlotEditDraftInput struct {
	SlotID      string
	Instruction string
	Before      blueprintdomain.SlotPayload
}

type GenerateSlotEditDraftResult struct {
	Payload     blueprintdomain.SlotPayload
	Content     string
	ParseError  error
	RepairError error
}

func GenerateSlotEditDraft(ctx context.Context, input GenerateSlotEditDraftInput, complete SlotEditCompleter) (GenerateSlotEditDraftResult, error) {
	beforeJSON, _ := json.Marshal(input.Before)
	prompt := SlotEditPrompt()
	user := SlotEditUserContext(input.SlotID, string(beforeJSON), input.Instruction)
	content, err := complete(ctx, prompt, user)
	if err != nil {
		return GenerateSlotEditDraftResult{}, err
	}
	parsed, parseErr := ParseSlotEditPayload(content)
	if parseErr == nil {
		return GenerateSlotEditDraftResult{Payload: parsed, Content: content}, nil
	}
	repaired, repairErr := complete(ctx, SlotEditRepairPrompt(prompt), SlotEditRepairUserContext(content))
	if repairErr == nil {
		parsed, parseErr = ParseSlotEditPayload(repaired)
		if parseErr == nil {
			return GenerateSlotEditDraftResult{Payload: parsed, Content: content}, nil
		}
	}
	result := GenerateSlotEditDraftResult{Content: content, ParseError: parseErr, RepairError: repairErr}
	return result, parseErr
}

func SlotEditPrompt() string {
	return `Anda mengubah SATU slot kisi-kisi Kurikulum Merdeka. Jangan hapus slot. Jangan membuat soal. Revisi hanya field slot.
Wajib patuh: tanpa KD/SK; CP, Elemen CP, TP, Materi, Level, Indikator. TP minimal lengkap ABCD: Audience = "Peserta didik"; Behavior = KKO + kompetensi; Condition = konteks/kondisi belajar; Degree = tingkat keberhasilan. Indikator wajib diawali/berisi stimulus: 'Disajikan ... peserta didik dapat ...'. KKO TP, level, dan indikator harus selaras.
Jika instruksi user umum seperti "perbaiki kisi-kisi", lakukan minimal satu peningkatan bermakna pada tujuanPembelajaran dan/atau indikatorSoal agar lebih spesifik, ABCD, terukur, dan selaras level kognitif. Jangan mengembalikan slot identik.
Kembalikan JSON object valid saja. Boleh root {"slot":{...}} atau langsung field di root. Field: capaianPembelajaran, elemenCp, tujuanPembelajaran, materiPokok, kelas, semester, cognitiveLevel, difficulty, indikatorSoal, questionType, points. WAJIB sertakan SEMUA field di atas dengan nilai final (yang berubah maupun yang dipertahankan), bukan hanya yang berubah.`
}

func SlotEditUserContext(slotID, beforeJSON, instruction string) string {
	return fmt.Sprintf("SlotID: %s\nSlot saat ini JSON:\n%s\n\nInstruksi user:\n%s", slotID, beforeJSON, instruction)
}

func SlotEditRepairPrompt(prompt string) string {
	return prompt + " Output sebelumnya tidak valid/terpotong. Perbaiki menjadi JSON valid saja, satu object slot lengkap, tanpa markdown."
}

func SlotEditRepairUserContext(content string) string {
	return fmt.Sprintf("Output sebelumnya:\n%s", content)
}

func ExtractSlotEditJSONContent(content string) string {
	content = strings.TrimSpace(content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)
	if start := strings.Index(content, "{"); start >= 0 {
		if end := strings.LastIndex(content, "}"); end > start {
			content = content[start : end+1]
		}
	}
	return content
}

func SlotEditResponseFormatOption() map[string]any {
	return map[string]any{"response_format": map[string]string{"type": "json_object"}}
}

func EmptySlotEditResponseError() error {
	return fmt.Errorf("empty slot edit response")
}

func EmptySlotEditContentError() error {
	return fmt.Errorf("empty slot edit content")
}
