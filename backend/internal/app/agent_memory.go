package app

import (
	"context"
	"encoding/json"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	"time"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	agentruntime "morfoschools/backend/internal/agents/runtime"
)

type agentSessionMemory struct {
	ActiveGoal           string                `json:"activeGoal,omitempty"`
	UserPreferences      []string              `json:"userPreferences,omitempty"`
	BlueprintDraftLedger blueprint.DraftLedger `json:"blueprintDraftLedger,omitempty"`
	UpdatedAt            string                `json:"updatedAt,omitempty"`
}

type agentBlueprintDraftMemo struct {
	DraftID   string                               `json:"draftId"`
	Range     string                               `json:"range,omitempty"`
	Status    string                               `json:"status"`
	Source    string                               `json:"source,omitempty"`
	Slots     []questionsdomain.BlueprintSlotDraft `json:"slots,omitempty"`
	CreatedAt string                               `json:"createdAt,omitempty"`
}

func (a *App) loadAgentSessionMemory(ctx context.Context, tenantID, sessionID, scopeKey string) agentSessionMemory {
	if a.db == nil || sessionID == "" {
		return agentSessionMemory{}
	}
	raw, err := agentruntime.LoadSessionMemoryJSON(ctx, a.db, tenantID, sessionID, scopeKey)
	if err != nil || len(raw) == 0 {
		return agentSessionMemory{}
	}
	var mem agentSessionMemory
	_ = json.Unmarshal(raw, &mem)
	return mem
}

func (a *App) saveAgentSessionMemory(ctx context.Context, tenantID, sessionID, scopeKey string, mem agentSessionMemory) {
	if a.db == nil || sessionID == "" {
		return
	}
	mem.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	raw, _ := json.Marshal(mem)
	_ = agentruntime.SaveSessionMemoryJSON(ctx, a.db, tenantID, sessionID, scopeKey, raw)
}

func (a *App) latestBlueprintDraft(ctx context.Context, tenantID, sessionID, scopeKey string) (agentBlueprintDraftMemo, bool) {
	mem := a.loadAgentSessionMemory(ctx, tenantID, sessionID, scopeKey)
	if entry, ok := blueprint.LatestActiveDraft(mem.BlueprintDraftLedger); ok {
		return agentDraftMemoFromBlueprintEntry(entry), true
	}
	return agentBlueprintDraftMemo{}, false
}
