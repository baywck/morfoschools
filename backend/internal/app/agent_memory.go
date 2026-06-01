package app

import (
	"context"
	"database/sql"
	"encoding/json"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	"time"

	blueprint "morfoschools/backend/internal/agents/blueprint"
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
	var raw []byte
	err := a.db.QueryRowContext(ctx, `SELECT memory_json FROM agent_session_memory WHERE session_id=$1`, sessionID).Scan(&raw)
	if err == sql.ErrNoRows {
		_, _ = a.db.ExecContext(ctx, `INSERT INTO agent_session_memory (session_id, tenant_id, scope_key, memory_json) VALUES ($1,$2,$3,'{}'::jsonb) ON CONFLICT (session_id) DO NOTHING`, sessionID, tenantID, scopeKey)
		return agentSessionMemory{}
	}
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
	_, _ = a.db.ExecContext(ctx, `
		INSERT INTO agent_session_memory (session_id, tenant_id, scope_key, memory_json, updated_at)
		VALUES ($1,$2,$3,$4::jsonb,now())
		ON CONFLICT (session_id) DO UPDATE SET memory_json=EXCLUDED.memory_json, updated_at=now(), scope_key=EXCLUDED.scope_key
	`, sessionID, tenantID, scopeKey, string(raw))
}

func (a *App) latestBlueprintDraft(ctx context.Context, tenantID, sessionID, scopeKey string) (agentBlueprintDraftMemo, bool) {
	mem := a.loadAgentSessionMemory(ctx, tenantID, sessionID, scopeKey)
	if entry, ok := blueprint.LatestActiveDraft(mem.BlueprintDraftLedger); ok {
		return agentDraftMemoFromBlueprintEntry(entry), true
	}
	return agentBlueprintDraftMemo{}, false
}
