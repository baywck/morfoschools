package app

import blueprint "morfoschools/backend/internal/agents/blueprint"

func repairMemoryBlueprintSlots(args agentCreateBlueprintSlotsArgs, ctxResp examCurriculumContextResponse) agentCreateBlueprintSlotsArgs {
	args.Slots = blueprint.RepairLegacySlotDrafts(args.Slots, blueprintCurriculumFromApp(ctxResp))
	return args
}
