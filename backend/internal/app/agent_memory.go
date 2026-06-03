package app

import (
	"context"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

type agentSessionMemory = orchestrator.SessionMemory
type agentBlueprintDraftMemo = orchestrator.BlueprintDraftMemo

func (a *App) loadAgentSessionMemory(ctx context.Context, tenantID, sessionID, scopeKey string) agentSessionMemory {
	return orchestrator.LoadSessionMemory(ctx, a.db, tenantID, sessionID, scopeKey)
}

func (a *App) saveAgentSessionMemory(ctx context.Context, tenantID, sessionID, scopeKey string, mem agentSessionMemory) {
	orchestrator.SaveSessionMemory(ctx, a.db, tenantID, sessionID, scopeKey, mem)
}

func (a *App) latestBlueprintDraft(ctx context.Context, tenantID, sessionID, scopeKey string) (agentBlueprintDraftMemo, bool) {
	mem := a.loadAgentSessionMemory(ctx, tenantID, sessionID, scopeKey)
	return orchestrator.LatestBlueprintDraft(mem, func(entry blueprint.DraftEntry) orchestrator.BlueprintDraftMemo {
		return agentDraftMemoFromBlueprintEntry(entry)
	})
}
