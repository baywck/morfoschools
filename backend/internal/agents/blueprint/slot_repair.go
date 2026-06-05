package blueprint

import "strings"

func NormalizeProposalDraftSlots(slots []SlotDraft, ctx CurriculumContext) []SlotDraft {
	_ = ctx
	out := append([]SlotDraft(nil), slots...)
	for i := range out {
		if out[i].Position <= 0 {
			out[i].Position = i + 1
		}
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
