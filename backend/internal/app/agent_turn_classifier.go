package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type agentTurnClassification struct {
	Mode               string          `json:"mode"`
	Workflow           string          `json:"workflow,omitempty"`
	Args               json.RawMessage `json:"args,omitempty"`
	Confidence         float64         `json:"confidence"`
	Reason             string          `json:"reason,omitempty"`
	NeedsClarification bool            `json:"needsClarification,omitempty"`
}

func (a *App) classifyAgentTurn(ctx context.Context, tenantID, userID string, roles []string, sessionID string, req aiChatRequest) (agentTurnClassification, error) {
	prompt := a.agentTurnClassifierPrompt(ctx, tenantID, sessionID, req)
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, Roles: roles, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return agentTurnClassification{}, err
	}
	extra := map[string]any{"response_format": map[string]string{"type": "json_object"}}
	resp, err := a.callLLMWithProviderOptions(ctx, provider, []llmMessage{{Role: "system", Content: prompt}, {Role: "user", Content: req.Message}}, 0.1, 900, extra)
	if err != nil {
		return agentTurnClassification{}, err
	}
	if len(resp.Choices) == 0 {
		return agentTurnClassification{}, fmt.Errorf("empty classifier response")
	}
	content := extractJSONObject(resp.Choices[0].Message.Content)
	var out agentTurnClassification
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		return agentTurnClassification{}, err
	}
	out.Mode = strings.ToLower(strings.TrimSpace(out.Mode))
	out.Workflow = strings.TrimSpace(out.Workflow)
	if len(out.Args) == 0 || string(out.Args) == "null" {
		out.Args = json.RawMessage(`{}`)
	}
	return out, nil
}

func (a *App) agentTurnClassifierPrompt(ctx context.Context, tenantID, sessionID string, req aiChatRequest) string {
	var b strings.Builder
	b.WriteString("Kamu adalah classifier intent untuk AI Agent Morfoschools. Balas JSON object valid saja. Jangan markdown. ")
	b.WriteString("Tugasmu HANYA menentukan mode percakapan, bukan membuat konten dan bukan menjalankan aksi. ")
	b.WriteString("Mode valid: discussion, planning, clarification, proposal_request, unsupported. ")
	b.WriteString("Workflow valid saat proposal_request: create_exam, edit_exam, create_exam_section, create_blueprint_slots, edit_blueprint_slot, edit_blueprint_slots. ")
	b.WriteString("Action plan/batch otomatis sudah dinonaktifkan. Permintaan audit semua kisi-kisi, perbaiki semua slot, pastikan semua parameter, atau cek kualitas menyeluruh harus diklasifikasikan sebagai discussion agar assistant membaca semua slot tersedia di AgentContextPack, menampilkan maksimal 5 masalah teratas, lalu meminta user mengajukan proposal perbaikan untuk 5 masalah tersebut. ")
	b.WriteString("Aturan penting: kamu adalah orkestrator utama. Backend tidak boleh menebak planning vs proposal dari keyword; keputusanmu menentukan routing. Planning/diskusi kisi-kisi bukan proposal. Kalimat seperti 'aku ingin membuat kisi-kisi', 'kita akan membuat 40 soal, sudah ada 5, kurang 35', 'aku berencana membuat 50 soal', 'bantu aku membuat kisi-kisi', 'ayo diskusi kisi-kisi' => planning/clarification, workflow kosong. ")
	b.WriteString("Proposal_request HANYA jika user eksplisit meminta penyimpanan/pengajuan proposal/aksi transaksi sekarang, misalnya 'buatkan proposal 5 slot', 'ajukan proposal', 'simpan draft ini', 'masukkan ke kisi-kisi', 'approve', 'konfirmasi', 'ok simpan'. Kata 'simpan', 'save', 'ajukan', 'proposal', 'masukkan', 'approve', atau 'konfirmasi' setelah assistant memberi draft kisi-kisi/soal berarti proposal_request untuk menyimpan draft tersebut. ")
	b.WriteString("PENTING khusus halaman kisi-kisi: kata 'buatkan', 'generate', 'siapkan', 'lanjutkan', 'buat 5 slot pertama', 'batch 1', atau angka/range seperti '1', '1-15', 'slot 6-10' TANPA kata simpan/proposal/ajukan/masukkan/approve/konfirmasi berarti mode=discussion: assistant harus membuat/menampilkan DRAFT untuk dibahas, bukan proposal. Draft diskusi boleh panjang sesuai permintaan user dan dapat direvisi per nomor slot. Baru setelah user eksplisit meminta simpan/proposal/ajukan/masukkan/approve/konfirmasi, gunakan proposal_request workflow=create_blueprint_slots. Jika user meminta perbaiki/ubah/edit slot/nomor/nomer/no existing atau range posisi existing DAN eksplisit ingin menyimpan perubahan, itu proposal_request workflow=edit_blueprint_slots; jika hanya meminta revisi draft, tetap discussion. ")
	b.WriteString("Angka jumlah soal dalam kalimat rencana tidak cukup untuk proposal. Jumlah menjadi proposal hanya jika ada perintah eksekusi sekarang. ")
	b.WriteString("Jika user minta delete/hapus exam, mode unsupported. ")
	b.WriteString("Output shape: {\"mode\":\"discussion|planning|clarification|proposal_request|unsupported\",\"workflow\":\"\",\"args\":{},\"confidence\":0.0,\"reason\":\"...\",\"needsClarification\":false}. ")
	b.WriteString("Active route: ")
	b.WriteString(req.Shadow.Route)
	b.WriteString(" Active entities: ")
	b.WriteString(activeEntitiesJSON(req.Shadow.ActiveEntities))
	b.WriteString(" AgentContextPack JSON: ")
	b.WriteString(a.agentContextPackJSONForTurn(ctx, tenantID, sessionID, req.Shadow.ActiveEntities, req.Message))
	if examID := strings.TrimSpace(req.Shadow.ActiveEntities["examId"]); examID != "" {
		ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
		if err == nil {
			b.WriteString(" Exam context: subject=")
			b.WriteString(ctxResp.SubjectName)
			b.WriteString(" grade=")
			b.WriteString(ctxResp.GradeLevel)
			b.WriteString(" phase=")
			b.WriteString(ctxResp.Phase)
			b.WriteString(" cpStatus=")
			b.WriteString(ctxResp.Status)
			b.WriteString(".")
		}
	}
	return b.String()
}

func extractJSONObject(content string) string {
	content = strings.TrimSpace(content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)
	if start := strings.Index(content, "{"); start >= 0 {
		if end := strings.LastIndex(content, "}"); end > start {
			return content[start : end+1]
		}
	}
	return content
}
