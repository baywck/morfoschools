package blueprint

import (
	"strings"

	curriculumdomain "morfoschools/backend/internal/domain/curriculum"
	questionsdomain "morfoschools/backend/internal/domain/questions"
)

func NormalizeProposalDraftSlots(slots []SlotDraft, ctx CurriculumContext) []SlotDraft {
	out := append([]SlotDraft(nil), slots...)
	for i := range out {
		if out[i].Position <= 0 {
			out[i].Position = i + 1
		}
		out[i].CognitiveLevel = curriculumdomain.NormalizeCognitiveLevel(out[i].CognitiveLevel)
		out[i].QuestionType = questionsdomain.NormalizeQuestionType(out[i].QuestionType)
		if strings.TrimSpace(out[i].QuestionType) == "" {
			out[i].QuestionType = "multiple_choice"
		}
		if out[i].Points <= 0 {
			out[i].Points = 1
		}
		if strings.TrimSpace(out[i].CapaianPembelajaran) == "" {
			out[i].CapaianPembelajaran = CPForElement(ctx, out[i].ElemenCP)
		}
	}
	return out
}

func CPForElement(ctx CurriculumContext, elemen string) string {
	elemen = strings.TrimSpace(strings.ToLower(elemen))
	for _, el := range ctx.Elements {
		if strings.TrimSpace(strings.ToLower(el.Name)) == elemen && strings.TrimSpace(el.Content) != "" {
			return strings.TrimSpace(el.Content)
		}
	}
	if ctx.Reference != nil && strings.TrimSpace(ctx.Reference.GeneralCP) != "" {
		return strings.TrimSpace(ctx.Reference.GeneralCP)
	}
	return ""
}
