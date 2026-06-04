package blueprints

import orchestrator "morfoschools/backend/internal/agents/orchestrator"

func ContextSlotSummariesFromAgentSlots(slots []AgentContextSlotSummary) []orchestrator.ContextSlotSummary {
	out := make([]orchestrator.ContextSlotSummary, 0, len(slots))
	for _, slot := range slots {
		out = append(out, ContextSlotSummaryFromAgentSlot(slot))
	}
	return out
}

func ContextSlotSummaryFromAgentSlot(slot AgentContextSlotSummary) orchestrator.ContextSlotSummary {
	return orchestrator.ContextSlotSummary{
		Position:            slot.Position,
		ElemenCP:            slot.ElemenCP,
		CapaianPembelajaran: slot.CapaianPembelajaran,
		TujuanPembelajaran:  slot.TujuanPembelajaran,
		MateriPokok:         slot.MateriPokok,
		CognitiveLevel:      slot.CognitiveLevel,
		QuestionType:        slot.QuestionType,
		IndikatorSoal:       slot.IndikatorSoal,
		Connected:           slot.Connected,
	}
}
