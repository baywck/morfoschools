package orchestrator

import (
	"context"
	"encoding/json"
	"time"

	blueprint "morfoschools/backend/internal/agents/blueprint"
	agentruntime "morfoschools/backend/internal/agents/runtime"
	questionsdomain "morfoschools/backend/internal/domain/questions"
)

type SessionMemory struct {
	ActiveGoal           string                `json:"activeGoal,omitempty"`
	UserPreferences      []string              `json:"userPreferences,omitempty"`
	BlueprintDraftLedger blueprint.DraftLedger `json:"blueprintDraftLedger,omitempty"`
	UpdatedAt            string                `json:"updatedAt,omitempty"`
}

type BlueprintDraftMemo struct {
	DraftID   string                               `json:"draftId"`
	Range     string                               `json:"range,omitempty"`
	Status    string                               `json:"status"`
	Source    string                               `json:"source,omitempty"`
	Slots     []questionsdomain.BlueprintSlotDraft `json:"slots,omitempty"`
	CreatedAt string                               `json:"createdAt,omitempty"`
}

func LoadSessionMemory(ctx context.Context, db agentruntime.Store, tenantID, sessionID, scopeKey string) SessionMemory {
	if db == nil || sessionID == "" {
		return SessionMemory{}
	}
	raw, err := agentruntime.LoadSessionMemoryJSON(ctx, db, tenantID, sessionID, scopeKey)
	if err != nil || len(raw) == 0 {
		return SessionMemory{}
	}
	var mem SessionMemory
	_ = json.Unmarshal(raw, &mem)
	return mem
}

func SaveSessionMemory(ctx context.Context, db agentruntime.Execer, tenantID, sessionID, scopeKey string, mem SessionMemory) {
	if db == nil || sessionID == "" {
		return
	}
	mem.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	raw, _ := json.Marshal(mem)
	_ = agentruntime.SaveSessionMemoryJSON(ctx, db, tenantID, sessionID, scopeKey, raw)
}

func LatestBlueprintDraft(mem SessionMemory, convert func(blueprint.DraftEntry) BlueprintDraftMemo) (BlueprintDraftMemo, bool) {
	if entry, ok := blueprint.LatestActiveDraft(mem.BlueprintDraftLedger); ok {
		return convert(entry), true
	}
	return BlueprintDraftMemo{}, false
}
