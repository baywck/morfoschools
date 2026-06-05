package blueprint

import (
	"fmt"
	"strings"

	"morfoschools/backend/internal/domain/curriculum"
)

type DraftValidationIssue struct {
	Position int    `json:"position"`
	Field    string `json:"field"`
	Message  string `json:"message"`
}

func ValidateDraftSlots(slots []SlotDraft, ctx Context) []DraftValidationIssue {
	issues := []DraftValidationIssue{}
	validElements := map[string]string{}
	for _, element := range ctx.Curriculum.Elements {
		name := strings.TrimSpace(element.Name)
		if name != "" {
			validElements[strings.ToLower(name)] = name
		}
	}
	for i, slot := range slots {
		position := slot.Position
		if position <= 0 {
			position = i + 1
		}
		require := func(field, value string) {
			if strings.TrimSpace(value) == "" {
				issues = append(issues, DraftValidationIssue{Position: position, Field: field, Message: fmt.Sprintf("slot %d field %s wajib terisi", position, field)})
			}
		}
		require("capaianPembelajaran", slot.CapaianPembelajaran)
		require("elemenCp", slot.ElemenCP)
		require("tujuanPembelajaran", slot.TujuanPembelajaran)
		require("materiPokok", slot.MateriPokok)
		require("indikatorSoal", slot.IndikatorSoal)
		require("cognitiveLevel", slot.CognitiveLevel)
		require("questionType", slot.QuestionType)
		if slot.Points <= 0 {
			issues = append(issues, DraftValidationIssue{Position: position, Field: "points", Message: fmt.Sprintf("slot %d points wajib diisi oleh LLM dan harus lebih dari 0", position)})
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
			if issue.Severity == curriculum.IssueError {
				issues = append(issues, DraftValidationIssue{Position: position, Field: issue.Field, Message: fmt.Sprintf("slot %d %s", position, issue.Message)})
			}
		}
		if len(validElements) > 0 && strings.TrimSpace(slot.ElemenCP) != "" {
			if _, ok := validElements[strings.ToLower(strings.TrimSpace(slot.ElemenCP))]; !ok {
				issues = append(issues, DraftValidationIssue{Position: position, Field: "elemenCp", Message: fmt.Sprintf("slot %d elemenCp tidak cocok kurikulum resmi", position)})
			}
		}
	}
	return issues
}

func RepairDraftSlots(slots []SlotDraft, ctx Context) []SlotDraft {
	// Do not invent or hydrate pedagogical values here. The LLM must
	// produce CP/TP/materi/indikator/questionType/points from user and
	// curriculum context; backend only normalizes harmless whitespace and
	// validates safety/technical constraints.
	out := append([]SlotDraft(nil), slots...)
	for i := range out {
		out[i].CapaianPembelajaran = strings.TrimSpace(out[i].CapaianPembelajaran)
		out[i].ElemenCP = strings.TrimSpace(out[i].ElemenCP)
		out[i].TujuanPembelajaran = strings.TrimSpace(out[i].TujuanPembelajaran)
		out[i].MateriPokok = strings.TrimSpace(out[i].MateriPokok)
		out[i].CognitiveLevel = strings.TrimSpace(out[i].CognitiveLevel)
		out[i].IndikatorSoal = strings.TrimSpace(out[i].IndikatorSoal)
		out[i].QuestionType = strings.TrimSpace(out[i].QuestionType)
	}
	return out
}

func DraftValidationMessage(issues []DraftValidationIssue) string {
	if len(issues) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("Draft kisi-kisi belum aman untuk disimpan sebagai sumber proposal karena ada field wajib yang kosong/tidak valid:\n")
	max := len(issues)
	if max > 8 {
		max = 8
	}
	for i := 0; i < max; i++ {
		issue := issues[i]
		b.WriteString(fmt.Sprintf("- Slot %d %s: %s\n", issue.Position, issue.Field, issue.Message))
	}
	b.WriteString("Silakan minta saya revisi draft ini dulu, lalu ajukan proposal setelah bersih.")
	return strings.TrimSpace(b.String())
}
