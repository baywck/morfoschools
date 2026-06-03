package app

import orchestrator "morfoschools/backend/internal/agents/orchestrator"

type agentEditBlueprintSlotArgs struct {
	SlotID      string      `json:"slotId"`
	Instruction string      `json:"instruction,omitempty"`
	Before      slotPayload `json:"before"`
	After       slotPayload `json:"after"`
}

type blueprintSlotAIDiff struct {
	Field  string `json:"field"`
	Label  string `json:"label"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type blueprintSlotAIEditResponse struct {
	ProposalID string                `json:"proposalId"`
	Workflow   orchestrator.Workflow `json:"workflow"`
	Before     slotPayload           `json:"before"`
	After      slotPayload           `json:"after"`
	Diff       []blueprintSlotAIDiff `json:"diff"`
	Warnings   []string              `json:"warnings,omitempty"`
	Preview    string                `json:"preview"`
}
