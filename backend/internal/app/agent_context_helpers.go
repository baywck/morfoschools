package app

import orchestrator "morfoschools/backend/internal/agents/orchestrator"

func isBlueprintPageRequest(req aiChatRequest) bool {
	return orchestrator.IsBlueprintPage(req.Shadow.Route, req.Shadow.ActiveEntities)
}
