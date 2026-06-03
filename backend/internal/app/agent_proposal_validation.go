package app

import (
	"context"
	"encoding/json"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

func (a *App) validatePendingBlueprintProposal(ctx context.Context, tenantID, userID string, workflow orchestrator.Workflow, raw json.RawMessage) map[string]string {
	if workflow != orchestrator.WorkflowCreateBlueprintSlots {
		return nil
	}
	var args agentCreateBlueprintSlotsArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return map[string]string{"proposal": "Proposal tidak bisa dibaca"}
	}
	return a.blueprintAgentWorkflowService().ValidateCreateBlueprintSlots(ctx, tenantID, userID, toBlueprintModuleCreateSlotsArgs(args))
}

func (a *App) agentProposalValidationMessage(ctx context.Context, tenantID, userID string, fields map[string]string) string {
	if len(fields) == 0 {
		return "Proposal belum bisa disimpan karena validasi gagal."
	}
	msg := a.askLLMForMessage(ctx, tenantID, userID, orchestrator.ProposalValidationPrompt(), orchestrator.ProposalValidationUserContext(fields))
	if msg != "" {
		return msg
	}
	return orchestrator.ProposalValidationFallbackMessage(fields)
}
