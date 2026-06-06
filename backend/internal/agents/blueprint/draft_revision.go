package blueprint

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (a *Agent) handleReviseDraft(ctx context.Context, req Request, bpCtx Context) (Response, error) {
	entry, ok := LatestActiveDraft(bpCtx.Drafts)
	if !ok {
		return Response{Message: Message{Role: "assistant", Content: "Belum ada draft kisi-kisi aktif untuk direvisi. Minta saya buat draft dulu, lalu sebutkan slot draft yang ingin direvisi."}}, nil
	}
	positions := draftRevisionPositions(req.Message, entry)
	if len(positions) == 0 {
		return Response{Message: Message{Role: "assistant", Content: "Sebutkan slot draft yang mau direvisi, misalnya `revisi draft slot 1: ubah level menjadi C6`."}}, nil
	}
	selected := SelectSlots(entry, positions)
	if len(selected) != len(positions) {
		return Response{Message: Message{Role: "assistant", Content: "Sebagian slot draft yang diminta tidak ditemukan. Periksa nomor slot draft lalu coba lagi."}}, nil
	}

	revisionCtx := bpCtx
	revisionCtx.Drafts = DraftLedger{Version: 1, Entries: []DraftEntry{{
		ID:        entry.ID,
		SessionID: entry.SessionID,
		TenantID:  entry.TenantID,
		ExamID:    entry.ExamID,
		Status:    DraftStatusActive,
		Source:    entry.Source,
		Slots:     selected,
		CreatedAt: entry.CreatedAt,
	}}}
	var out SlotDraftJSONOutput
	if err := a.llm.CompleteJSON(ctx, LLMRequest{SystemPrompt: DraftRevisionJSONPrompt(a.policy), UserPrompt: req.Message, Context: revisionCtx, Mode: ModeReviseDraft}, &out); err != nil {
		return Response{}, err
	}
	revised := RepairDraftSlots(out.Slots, bpCtx)
	if len(revised) != len(selected) {
		return Response{Message: Message{Role: "assistant", Content: "Revisi draft belum bisa diterapkan karena hasil revisi tidak sesuai jumlah slot yang diminta. Coba sebutkan revisi untuk slot tertentu."}}, nil
	}
	wanted := map[int]bool{}
	for _, position := range positions {
		wanted[position] = true
	}
	for i := range revised {
		if revised[i].Position == 0 {
			revised[i].Position = selected[i].Position
		}
		if !wanted[revised[i].Position] {
			revised[i].Position = selected[i].Position
		}
	}
	merged := mergeDraftSlotRevisions(entry.Slots, revised)
	if issues := ValidateDraftSlots(merged, bpCtx); len(issues) > 0 {
		return Response{Message: Message{Role: "assistant", Content: DraftValidationMessage(issues)}}, nil
	}
	next := NewTenantDraftEntry(req.TenantID, req.SessionID, req.ExamID, merged, DraftSourceRevised, time.Now().UTC())
	if err := a.store.SaveDraftEntry(ctx, next); err != nil {
		return Response{}, err
	}
	content := RenderDraftRevision(out.Topic, revised)
	return Response{Message: Message{Role: "assistant", Content: content}}, nil
}

func draftRevisionPositions(message string, entry DraftEntry) []int {
	positions := ExtractSlotPositions(message)
	if len(positions) == 0 {
		return nil
	}
	actual := map[int]bool{}
	for _, slot := range entry.Slots {
		actual[slot.Position] = true
	}
	allActual := true
	for _, position := range positions {
		if !actual[position] {
			allActual = false
			break
		}
	}
	if allActual {
		return positions
	}
	mapped := make([]int, 0, len(positions))
	for _, ordinal := range positions {
		if ordinal <= 0 || ordinal > len(entry.Slots) {
			return positions
		}
		mapped = append(mapped, entry.Slots[ordinal-1].Position)
	}
	return mapped
}

func mergeDraftSlotRevisions(original, revised []SlotDraft) []SlotDraft {
	byPosition := map[int]SlotDraft{}
	for _, slot := range revised {
		byPosition[slot.Position] = slot
	}
	out := make([]SlotDraft, 0, len(original))
	for _, slot := range original {
		if next, ok := byPosition[slot.Position]; ok {
			if next.CreatedAt.IsZero() {
				next.CreatedAt = slot.CreatedAt
			}
			out = append(out, next)
			continue
		}
		out = append(out, slot)
	}
	return out
}

func RenderDraftRevision(topic string, slots []SlotDraft) string {
	var b strings.Builder
	b.WriteString("Draft kisi-kisi sudah direvisi")
	if strings.TrimSpace(topic) != "" {
		b.WriteString(": ")
		b.WriteString(strings.TrimSpace(topic))
	}
	b.WriteString("\n\n")
	for i, slot := range slots {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(fmt.Sprintf("%d. %s · %s · %s\n", slot.Position, strings.TrimSpace(slot.ElemenCP), strings.TrimSpace(slot.CognitiveLevel), strings.TrimSpace(slot.QuestionType)))
		b.WriteString("Materi: ")
		b.WriteString(strings.TrimSpace(slot.MateriPokok))
		b.WriteString("\nTP: ")
		b.WriteString(strings.TrimSpace(slot.TujuanPembelajaran))
		b.WriteString("\nIndikator: ")
		b.WriteString(strings.TrimSpace(slot.IndikatorSoal))
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}
