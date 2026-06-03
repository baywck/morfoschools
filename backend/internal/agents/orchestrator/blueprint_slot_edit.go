package orchestrator

import (
	"fmt"
	"strings"
)

func BlueprintSlotEditPrompt() string {
	return `Anda mengubah SATU slot kisi-kisi Kurikulum Merdeka. Jangan hapus slot. Jangan membuat soal. Revisi hanya field slot.
Wajib patuh: tanpa KD/SK; CP, Elemen CP, TP, Materi, Level, Indikator. TP minimal lengkap ABCD: Audience = "Peserta didik"; Behavior = KKO + kompetensi; Condition = konteks/kondisi belajar; Degree = tingkat keberhasilan. Indikator wajib diawali/berisi stimulus: 'Disajikan ... peserta didik dapat ...'. KKO TP, level, dan indikator harus selaras.
Jika instruksi user umum seperti "perbaiki kisi-kisi", lakukan minimal satu peningkatan bermakna pada tujuanPembelajaran dan/atau indikatorSoal agar lebih spesifik, ABCD, terukur, dan selaras level kognitif. Jangan mengembalikan slot identik.
Kembalikan JSON object valid saja. Boleh root {"slot":{...}} atau langsung field di root. Field: capaianPembelajaran, elemenCp, tujuanPembelajaran, materiPokok, kelas, semester, cognitiveLevel, difficulty, indikatorSoal, questionType, points. WAJIB sertakan SEMUA field di atas dengan nilai final (yang berubah maupun yang dipertahankan), bukan hanya yang berubah.`
}

func BlueprintSlotEditUserContext(slotID, beforeJSON, instruction string) string {
	return fmt.Sprintf("SlotID: %s\nSlot saat ini JSON:\n%s\n\nInstruksi user:\n%s", slotID, beforeJSON, instruction)
}

func BlueprintSlotEditRepairPrompt(prompt string) string {
	return prompt + " Output sebelumnya tidak valid/terpotong. Perbaiki menjadi JSON valid saja, satu object slot lengkap, tanpa markdown."
}

func IsCPRepairInstruction(instruction string) bool {
	lower := strings.ToLower(instruction)
	return strings.Contains(lower, "cp") || strings.Contains(lower, "capaian pembelajaran")
}

func MissingInstructionFields() map[string]string {
	return map[string]string{"instruction": "Instruksi perubahan wajib diisi"}
}

func NoMeaningfulSlotChangeFields() map[string]string {
	return map[string]string{"instruction": "AI tidak menghasilkan perubahan bermakna. Coba instruksi lebih spesifik (mis. sebutkan field dan target perubahan)."}
}

func HasTextPtr(value *string) bool {
	return strings.TrimSpace(StringPtrValue(value)) != ""
}

func ShouldDeterministicCPRepair(instruction string, beforeCP, beforeElement *string) bool {
	return IsCPRepairInstruction(instruction) && !HasTextPtr(beforeCP) && HasTextPtr(beforeElement)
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

func BlueprintSlotEditRepairUserContext(content string) string {
	return "Perbaiki JSON slot edit ini menjadi valid dan lengkap: " + content
}
