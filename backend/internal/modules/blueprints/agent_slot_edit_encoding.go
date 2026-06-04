package blueprints

import blueprint "morfoschools/backend/internal/agents/blueprint"

func EncodeAgentEditBlueprintSlotProposal(items []AgentEditBlueprintSlotArgs) (string, []byte) {
	if len(items) == 1 {
		raw, _ := EncodeAgentEditBlueprintSlotArgs(items[0])
		return blueprint.EditProposalWorkflowFromCount(len(items)), raw
	}
	raw, _ := EncodeAgentEditBlueprintSlotsArgs(AgentEditBlueprintSlotsArgs{Items: items})
	return blueprint.EditProposalWorkflowFromCount(len(items)), raw
}
