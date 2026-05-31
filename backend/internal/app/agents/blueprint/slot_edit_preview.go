package blueprint

import domainblueprints "morfoschools/backend/internal/domain/blueprints"

type SlotEditDiff = domainblueprints.SlotEditDiff

type SlotEditComparable = domainblueprints.SlotEditComparable

func SlotSummaryComparable(slot SlotSummary) SlotEditComparable {
	return SlotEditComparable{CapaianPembelajaran: slot.CapaianPembelajaran, ElemenCP: slot.ElemenCP, TujuanPembelajaran: slot.TujuanPembelajaran, MateriPokok: slot.MateriPokok, CognitiveLevel: slot.CognitiveLevel, Difficulty: slot.Difficulty, IndikatorSoal: slot.IndikatorSoal, QuestionType: slot.QuestionType}
}

func SlotDraftComparable(slot SlotDraft) SlotEditComparable {
	return SlotEditComparable{CapaianPembelajaran: slot.CapaianPembelajaran, ElemenCP: slot.ElemenCP, TujuanPembelajaran: slot.TujuanPembelajaran, MateriPokok: slot.MateriPokok, CognitiveLevel: slot.CognitiveLevel, IndikatorSoal: slot.IndikatorSoal, QuestionType: slot.QuestionType}
}

func BuildSlotEditDiff(before, after SlotEditComparable) []SlotEditDiff {
	return domainblueprints.BuildSlotEditDiff(before, after)
}

func RenderSlotEditPreview(diff []SlotEditDiff, warnings []string) string {
	return domainblueprints.RenderSlotEditPreview(diff, warnings)
}
