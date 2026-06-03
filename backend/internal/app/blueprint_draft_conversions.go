package app

import (
	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

func agentDraftMemoFromBlueprintEntry(entry blueprint.DraftEntry) orchestrator.BlueprintDraftMemo {
	return orchestrator.BlueprintDraftMemoFromEntry(entry, orchestrator.BlueprintSlotDraftsFromAgentSlots(entry.Slots))
}
