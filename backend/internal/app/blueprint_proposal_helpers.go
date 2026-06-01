package app

import (
	"strings"

	blueprint "morfoschools/backend/internal/agents/blueprint"
)

func repairMemoryBlueprintSlots(args agentCreateBlueprintSlotsArgs, ctxResp examCurriculumContextResponse) agentCreateBlueprintSlotsArgs {
	ctx := blueprintCurriculumFromApp(ctxResp)
	for i := range args.Slots {
		if args.Slots[i].Position <= 0 {
			args.Slots[i].Position = i + 1
		}
		if strings.TrimSpace(args.Slots[i].KelasSemester) == "" {
			args.Slots[i].KelasSemester = "Sesuai exam aktif"
		}
		if strings.TrimSpace(args.Slots[i].CapaianPembelajaran) == "" {
			args.Slots[i].CapaianPembelajaran = blueprint.CPForElement(ctx, args.Slots[i].ElemenCP)
		}
	}
	return args
}
