package blueprint

import (
	"fmt"
	"strings"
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
		if len(validElements) > 0 && strings.TrimSpace(slot.ElemenCP) != "" {
			if _, ok := validElements[strings.ToLower(strings.TrimSpace(slot.ElemenCP))]; !ok {
				issues = append(issues, DraftValidationIssue{Position: position, Field: "elemenCp", Message: fmt.Sprintf("slot %d elemenCp tidak cocok kurikulum resmi", position)})
			}
		}
	}
	return issues
}

func RepairDraftSlots(slots []SlotDraft, ctx Context) []SlotDraft {
	validElements := map[string]CurriculumElement{}
	for _, element := range ctx.Curriculum.Elements {
		name := strings.TrimSpace(element.Name)
		if name != "" {
			validElements[strings.ToLower(name)] = CurriculumElement{Name: name, Content: strings.TrimSpace(element.Content)}
		}
	}
	out := append([]SlotDraft(nil), slots...)
	for i := range out {
		key := strings.ToLower(strings.TrimSpace(out[i].ElemenCP))
		if element, ok := validElements[key]; ok {
			out[i].ElemenCP = element.Name
			if strings.TrimSpace(out[i].CapaianPembelajaran) == "" && element.Content != "" {
				out[i].CapaianPembelajaran = element.Content
			}
		}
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
