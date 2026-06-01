package app

import (
	"strings"

	curriculumdomain "morfoschools/backend/internal/domain/curriculum"
	questionsdomain "morfoschools/backend/internal/domain/questions"
)

func repairMemoryBlueprintSlots(args agentCreateBlueprintSlotsArgs, ctxResp examCurriculumContextResponse) agentCreateBlueprintSlotsArgs {
	for i := range args.Slots {
		if args.Slots[i].Position <= 0 {
			args.Slots[i].Position = i + 1
		}
		args.Slots[i].CognitiveLevel = curriculumdomain.NormalizeCognitiveLevel(args.Slots[i].CognitiveLevel)
		args.Slots[i].QuestionType = questionsdomain.NormalizeQuestionType(args.Slots[i].QuestionType)
		if strings.TrimSpace(args.Slots[i].QuestionType) == "" {
			args.Slots[i].QuestionType = "multiple_choice"
		}
		if args.Slots[i].Points <= 0 {
			args.Slots[i].Points = 1
		}
		if strings.TrimSpace(args.Slots[i].KelasSemester) == "" {
			args.Slots[i].KelasSemester = "Sesuai exam aktif"
		}
		if strings.TrimSpace(args.Slots[i].CapaianPembelajaran) == "" {
			args.Slots[i].CapaianPembelajaran = curriculumCPForElement(ctxResp, args.Slots[i].ElemenCP)
		}
	}
	return args
}

func curriculumCPForElement(ctxResp examCurriculumContextResponse, elemen string) string {
	elemen = strings.TrimSpace(strings.ToLower(elemen))
	for _, el := range ctxResp.Elements {
		if strings.TrimSpace(strings.ToLower(el.Name)) == elemen && strings.TrimSpace(el.Content) != "" {
			return strings.TrimSpace(el.Content)
		}
	}
	if ctxResp.Reference != nil && strings.TrimSpace(ctxResp.Reference.GeneralCP) != "" {
		return strings.TrimSpace(ctxResp.Reference.GeneralCP)
	}
	return ""
}
