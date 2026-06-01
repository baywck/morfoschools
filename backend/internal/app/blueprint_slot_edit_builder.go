package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	"morfoschools/backend/internal/platform/textutil"
)

func (a *App) buildDeterministicBlueprintSlotRepair(ctx context.Context, tenantID, examID, instruction string, before slotPayload) (slotPayload, bool) {
	lower := strings.ToLower(instruction)
	if !(strings.Contains(lower, "cp") || strings.Contains(lower, "capaian pembelajaran")) {
		return slotPayload{}, false
	}
	if before.CapaianPembelajaran != nil && strings.TrimSpace(*before.CapaianPembelajaran) != "" {
		return slotPayload{}, false
	}
	if before.ElemenCP == nil || strings.TrimSpace(*before.ElemenCP) == "" {
		return slotPayload{}, false
	}
	ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
	if err != nil {
		return slotPayload{}, false
	}
	cp := blueprint.CPForElement(blueprintCurriculumFromApp(ctxResp), *before.ElemenCP)
	if strings.TrimSpace(cp) == "" {
		return slotPayload{}, false
	}
	after := before
	after.CapaianPembelajaran = textutil.StringPtrIfNotEmpty(cp)
	return after, true
}

func (a *App) repairBlueprintSlotEditPayload(ctx context.Context, tenantID, examID string, payload slotPayload) slotPayload {
	if payload.ElemenCP == nil || strings.TrimSpace(*payload.ElemenCP) == "" {
		return payload
	}
	ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
	if err != nil {
		return payload
	}
	wanted := strings.TrimSpace(strings.ToLower(*payload.ElemenCP))
	for _, el := range ctxResp.Elements {
		if strings.TrimSpace(strings.ToLower(el.Name)) == wanted {
			name := strings.TrimSpace(el.Name)
			payload.ElemenCP = &name
			if strings.TrimSpace(el.Content) != "" {
				content := strings.TrimSpace(el.Content)
				payload.CapaianPembelajaran = &content
			}
			return payload
		}
	}
	return payload
}

func (a *App) generateBlueprintSlotEditDraft(ctx context.Context, tenantID, userID, slotID, instruction string, before slotPayload) (slotPayload, error) {
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return slotPayload{}, err
	}
	beforeJSON, _ := json.Marshal(before)
	prompt := `Anda mengubah SATU slot kisi-kisi Kurikulum Merdeka. Jangan hapus slot. Jangan membuat soal. Revisi hanya field slot.
Wajib patuh: tanpa KD/SK; CP, Elemen CP, TP, Materi, Level, Indikator. TP minimal lengkap ABCD: Audience = "Peserta didik"; Behavior = KKO + kompetensi; Condition = konteks/kondisi belajar; Degree = tingkat keberhasilan. Indikator wajib diawali/berisi stimulus: 'Disajikan ... peserta didik dapat ...'. KKO TP, level, dan indikator harus selaras.
Jika instruksi user umum seperti "perbaiki kisi-kisi", lakukan minimal satu peningkatan bermakna pada tujuanPembelajaran dan/atau indikatorSoal agar lebih spesifik, ABCD, terukur, dan selaras level kognitif. Jangan mengembalikan slot identik.
Kembalikan JSON object valid saja. Boleh root {"slot":{...}} atau langsung field di root. Field: capaianPembelajaran, elemenCp, tujuanPembelajaran, materiPokok, kelas, semester, cognitiveLevel, difficulty, indikatorSoal, questionType, points. WAJIB sertakan SEMUA field di atas dengan nilai final (yang berubah maupun yang dipertahankan), bukan hanya yang berubah.`
	user := fmt.Sprintf("SlotID: %s\nSlot saat ini JSON:\n%s\n\nInstruksi user:\n%s", slotID, string(beforeJSON), instruction)
	content, err := a.callBlueprintSlotEditLLMJSON(ctx, provider, prompt, user)
	if err != nil {
		return slotPayload{}, err
	}
	parsed, parseErr := parseBlueprintSlotEditPayload(content)
	if parseErr == nil {
		return parsed, nil
	}
	repairPrompt := prompt + " Output sebelumnya tidak valid/terpotong. Perbaiki menjadi JSON valid saja, satu object slot lengkap, tanpa markdown."
	repaired, repairErr := a.callBlueprintSlotEditLLMJSON(ctx, provider, repairPrompt, "Perbaiki JSON slot edit ini menjadi valid dan lengkap: "+content)
	if repairErr == nil {
		parsed, parseErr = parseBlueprintSlotEditPayload(repaired)
		if parseErr == nil {
			return parsed, nil
		}
	}
	a.logger.Error("blueprint slot edit parse failed", "content", content, "error", parseErr, "repairError", repairErr)
	return slotPayload{}, parseErr
}

func parseBlueprintSlotEditPayload(content string) (slotPayload, error) {
	var wrapped struct {
		Slot *slotPayload `json:"slot"`
	}
	if err := json.Unmarshal([]byte(content), &wrapped); err == nil && wrapped.Slot != nil && slotPayloadHasEditableValue(*wrapped.Slot) {
		return *wrapped.Slot, nil
	}
	var flat slotPayload
	if err := json.Unmarshal([]byte(content), &flat); err != nil {
		return slotPayload{}, err
	}
	return flat, nil
}

func slotPayloadHasEditableValue(p slotPayload) bool {
	return p.CapaianPembelajaran != nil || p.ElemenCP != nil || p.TujuanPembelajaran != nil || p.MateriPokok != nil || p.Kelas != nil || p.Semester != nil || p.CognitiveLevel != nil || p.Difficulty != nil || p.IndikatorSoal != nil || p.QuestionType != nil || p.Points != nil
}

func (a *App) callBlueprintSlotEditLLMJSON(ctx context.Context, provider resolvedAIProvider, prompt, userMessage string) (string, error) {
	extra := map[string]any{"response_format": map[string]string{"type": "json_object"}}
	resp, err := a.callLLMWithProviderOptions(ctx, provider, []llmMessage{{Role: "system", Content: prompt}, {Role: "user", Content: userMessage}}, 0.2, 6000, extra)
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", fmt.Errorf("empty slot edit response")
	}
	content := strings.TrimSpace(resp.Choices[0].Message.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)
	if start := strings.Index(content, "{"); start >= 0 {
		if end := strings.LastIndex(content, "}"); end > start {
			content = content[start : end+1]
		}
	}
	if content == "" {
		return "", fmt.Errorf("empty slot edit content")
	}
	return content, nil
}
