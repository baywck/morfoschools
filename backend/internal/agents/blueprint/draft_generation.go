package blueprint

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (a *Agent) handleDraft(ctx context.Context, req Request, bpCtx Context) (Response, error) {
	var out SlotDraftJSONOutput
	err := a.llm.CompleteJSON(ctx, LLMRequest{SystemPrompt: JSONSlotGenerationPrompt(a.policy), UserPrompt: req.Message, Context: bpCtx, Mode: ModeDraft}, &out)
	if err != nil {
		return Response{}, err
	}
	slots := RepairDraftSlots(out.Slots, bpCtx)
	slots = positionDraftSlotsAfterExisting(slots, bpCtx.Blueprint.ExistingSlotCount)
	if issues := ValidateDraftSlots(slots, bpCtx); len(issues) > 0 {
		return Response{Message: Message{Role: "assistant", Content: DraftValidationMessage(issues)}}, nil
	}
	entry := NewTenantDraftEntry(req.TenantID, req.SessionID, req.ExamID, slots, DraftSourceAssistant, time.Now().UTC())
	if err := a.store.SaveDraftEntry(ctx, entry); err != nil {
		return Response{}, err
	}
	content := RenderDraft(out.Topic, entry.Slots)
	return Response{Message: Message{Role: "assistant", Content: content}}, nil
}

func positionDraftSlotsAfterExisting(slots []SlotDraft, existingCount int) []SlotDraft {
	if existingCount < 0 {
		existingCount = 0
	}
	out := append([]SlotDraft(nil), slots...)
	for i := range out {
		out[i].Position = existingCount + i + 1
	}
	return out
}

func RenderDraft(topic string, slots []SlotDraft) string {
	var b strings.Builder
	topic = strings.TrimSpace(topic)
	if topic != "" {
		b.WriteString("Draft kisi-kisi: ")
		b.WriteString(topic)
		b.WriteString("\n\n")
	}
	for i, slot := range slots {
		if i > 0 {
			b.WriteString("\n")
		}
		position := slot.Position
		if position <= 0 {
			position = i + 1
		}
		b.WriteString(fmt.Sprintf("%d. %s · %s · %s\n", position, strings.TrimSpace(slot.ElemenCP), strings.TrimSpace(slot.CognitiveLevel), strings.TrimSpace(slot.QuestionType)))
		b.WriteString("CP: ")
		b.WriteString(strings.TrimSpace(slot.CapaianPembelajaran))
		b.WriteString("\n")
		b.WriteString("Materi: ")
		b.WriteString(strings.TrimSpace(slot.MateriPokok))
		b.WriteString("\n")
		b.WriteString("TP: ")
		b.WriteString(strings.TrimSpace(slot.TujuanPembelajaran))
		b.WriteString("\n")
		b.WriteString("Indikator: ")
		b.WriteString(strings.TrimSpace(slot.IndikatorSoal))
		b.WriteString("\n")
	}
	return strings.TrimSpace(b.String())
}
