package blueprints

func EncodeAgentEditBlueprintSlotProposal(items []AgentEditBlueprintSlotArgs) (string, []byte) {
	if len(items) == 1 {
		raw, _ := EncodeAgentEditBlueprintSlotArgs(items[0])
		return "edit_blueprint_slot", raw
	}
	raw, _ := EncodeAgentEditBlueprintSlotsArgs(AgentEditBlueprintSlotsArgs{Items: items})
	return "edit_blueprint_slots", raw
}
