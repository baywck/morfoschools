package app

import orchestrator "morfoschools/backend/internal/agents/orchestrator"

func slotPayloadComparableInput(p slotPayload) orchestrator.SlotPayloadComparableInput {
	return orchestrator.SlotPayloadComparableInput{
		CapaianPembelajaran: p.CapaianPembelajaran,
		ElemenCP:            p.ElemenCP,
		TujuanPembelajaran:  p.TujuanPembelajaran,
		MateriPokok:         p.MateriPokok,
		CognitiveLevel:      p.CognitiveLevel,
		Difficulty:          p.Difficulty,
		IndikatorSoal:       p.IndikatorSoal,
		QuestionType:        p.QuestionType,
	}
}
