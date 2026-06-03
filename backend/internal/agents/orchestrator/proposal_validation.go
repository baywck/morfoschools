package orchestrator

import (
	"fmt"
	"sort"
	"strings"
)

func ErrorMessagePrompt() string {
	return "Kamu adalah AI assistant untuk sistem LMS. User mengalami masalah. Buat pesan singkat yang helpful dalam Bahasa Indonesia. " +
		"Jelaskan masalahnya dan sarankan langkah selanjutnya. Maksimal 2-3 kalimat. Jangan gunakan emoji berlebihan."
}

func ErrorMessageUserContext(situation, detail string) string {
	return fmt.Sprintf("Situasi: %s\nDetail: %s", situation, detail)
}

func InvalidBlueprintSlotEditError(detail string) error {
	return fmt.Errorf("invalid blueprint slot edit: %s", detail)
}

func InvalidBlueprintProposalError(detail string) error {
	return fmt.Errorf("invalid blueprint proposal: %s", detail)
}

func UnwiredBlueprintProposalWorkflowError(workflow any) error {
	return fmt.Errorf("blueprint proposal workflow %q is not wired yet", workflow)
}

func ShouldValidateCreateBlueprintSlotsProposal(workflow Workflow) bool {
	return workflow == WorkflowCreateBlueprintSlots
}

func UnreadableProposalFields() map[string]string {
	return map[string]string{"proposal": "Proposal tidak bisa dibaca"}
}

func ProposalExecutionErrorJSON(err error) []byte {
	return MustJSONBytes(map[string]any{"error": err.Error()})
}

func ProposalResultJSON(result any) []byte {
	return MustJSONBytes(result)
}

func ProposalValidationJSON(fields map[string]string) []byte {
	return MustJSONBytes(map[string]any{"fields": fields})
}

func EmptyLLMResponseError() error {
	return fmt.Errorf("empty LLM response")
}

func EmptyIntentResponseError() error {
	return fmt.Errorf("empty intent response")
}

func EmptyLLMMessageFallback(fallback string) string {
	return fallback
}

func ErrorMessageFallback(situation string) string {
	return fmt.Sprintf("Terjadi masalah: %s. Silakan coba lagi.", situation)
}

func ProposalValidationPrompt() string {
	return "Kamu adalah AI assistant untuk sistem LMS. Proposal kisi-kisi user tidak lolos validasi. " +
		"Buat pesan singkat dalam Bahasa Indonesia yang menjelaskan masalahnya dan cara memperbaiki. " +
		"Maksimal 4-5 baris. Jangan emoji berlebihan."
}

func ProposalValidationUserContext(fields map[string]string) string {
	return fmt.Sprintf("Validation errors:\n%s", FormatValidationFields(fields))
}

func MissingFieldsSituation() string {
	return "User ingin membuat proposal tapi informasi belum lengkap"
}

func MissingFieldsMessage(fields []string) string {
	return "Saya butuh info berikut dulu sebelum membuat proposal: " + strings.Join(fields, ", ")
}

func MissingFieldsDetail(fields []string) string {
	return fmt.Sprintf("Field yang dibutuhkan: %s", strings.Join(fields, ", "))
}

func FormatValidationFields(fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var detail strings.Builder
	for _, key := range keys {
		detail.WriteString(fmt.Sprintf("- %s: %s\n", key, fields[key]))
	}
	return detail.String()
}

func SummarizeProposalResult(result WorkflowResult) string {
	switch result.Workflow {
	case WorkflowCreateBlueprintSlots:
		n := intFromAny(result.Data["createdSlots"])
		if n <= 0 {
			return "⚠️ Tidak ada slot kisi-kisi yang dibuat. Proposal tidak berisi slot valid."
		}
		return fmt.Sprintf("✅ %d slot kisi-kisi berhasil dibuat.", n)
	case WorkflowEditBlueprintSlot:
		return "✅ Slot kisi-kisi berhasil diperbarui."
	case WorkflowEditBlueprintSlots:
		n := intFromAny(result.Data["updatedSlots"])
		if n <= 0 {
			return "⚠️ Tidak ada slot yang diperbarui."
		}
		return fmt.Sprintf("✅ %d slot kisi-kisi berhasil diperbarui.", n)
	case WorkflowCreateExam:
		content := "✅ Exam berhasil dibuat."
		if examID, ok := result.Data["examId"].(string); ok && examID != "" {
			content += "\n\nExam ID: " + examID
		}
		return content
	case WorkflowCreateExamSection:
		return "✅ Bagian/section exam berhasil dibuat."
	case WorkflowEditExam:
		return "✅ Detail exam berhasil diperbarui."
	}
	content := "✅ Proposal dikonfirmasi dan berhasil disimpan."
	if examID, ok := result.Data["examId"].(string); ok && examID != "" {
		content += "\n\nExam ID: " + examID
	}
	return content
}

func intFromAny(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 0
}

func HasProposalValidationFields(fields map[string]string) bool {
	return len(fields) > 0
}

func ProposalValidationFailedReason() string {
	return "validation failed"
}

func ChatMessageRoleAssistant() string {
	return "assistant"
}

func ChatMessageRoleUser() string {
	return "user"
}

func ZeroTokenUsage() int {
	return 0
}

func ProposalCreatedChatResponse(content, sessionID, proposalID string, workflow Workflow, preview string) map[string]any {
	return map[string]any{
		"message":    map[string]string{"role": ChatMessageRoleAssistant(), "content": content},
		"sessionId":  sessionID,
		"tokens":     ZeroTokenUsage(),
		"proposalId": proposalID,
		"proposal": map[string]any{
			"id":               proposalID,
			"proposalId":       proposalID,
			"workflow":         string(workflow),
			"toolName":         string(workflow),
			"preview":          preview,
			"confirmationText": preview,
		},
	}
}

func BlueprintAgentChatResponse(content, sessionID string, tokens int, suggestedActions []SuggestedAction) map[string]any {
	return DiscussionChatResponse(content, sessionID, tokens, suggestedActions)
}

func DiscussionChatResponse(content, sessionID string, tokens int, suggestedActions []SuggestedAction) map[string]any {
	return map[string]any{"message": map[string]string{"role": ChatMessageRoleAssistant(), "content": content}, "sessionId": sessionID, "tokens": tokens, "suggestedActions": suggestedActions}
}

func AssistantChatResponse(content, sessionID string) map[string]any {
	return map[string]any{"message": map[string]string{"role": ChatMessageRoleAssistant(), "content": content}, "sessionId": sessionID, "tokens": ZeroTokenUsage()}
}

func ConfirmedProposalChatResponse(content, sessionID string, result WorkflowResult) map[string]any {
	return map[string]any{"message": map[string]string{"role": ChatMessageRoleAssistant(), "content": content}, "sessionId": sessionID, "tokens": ZeroTokenUsage(), "mutated": true, "result": result}
}

func ProposalValidationChatResponse(content, sessionID string, fields map[string]string) map[string]any {
	return map[string]any{"message": map[string]string{"role": ChatMessageRoleAssistant(), "content": content}, "sessionId": sessionID, "tokens": ZeroTokenUsage(), "mutated": false, "validation": fields}
}

func ProposalValidationMessageOrFallback(message string, fields map[string]string) string {
	if message != "" {
		return message
	}
	return ProposalValidationFailureMessage(fields)
}

func ProposalValidationFailureMessage(fields map[string]string) string {
	if len(fields) == 0 {
		return "Proposal belum bisa disimpan karena validasi gagal."
	}
	return ProposalValidationFallbackMessage(fields)
}

func ProposalValidationFallbackMessage(fields map[string]string) string {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("Proposal belum bisa disimpan karena masih ada bagian yang belum memenuhi aturan.\n\n")
	b.WriteString("Perlu diperbaiki:\n")
	for _, key := range keys {
		b.WriteString(fmt.Sprintf("- %s: %s\n", key, fields[key]))
	}
	return b.String()
}
