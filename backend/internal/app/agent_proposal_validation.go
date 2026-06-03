package app

import (
	"context"
	"encoding/json"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

func (a *App) validateAgentProposalBeforeConfirm(ctx context.Context, tenantID, userID string, workflow orchestrator.Workflow, raw json.RawMessage) map[string]string {
	switch workflow {
	case orchestrator.WorkflowCreateBlueprintSlots:
		var args agentCreateBlueprintSlotsArgs
		if err := json.Unmarshal(raw, &args); err != nil {
			return map[string]string{"proposal": "Proposal tidak bisa dibaca"}
		}
		return a.blueprintAgentWorkflowService().ValidateCreateBlueprintSlots(ctx, tenantID, userID, toBlueprintModuleCreateSlotsArgs(args))
	}
	return nil
}

// buildAgentProposalValidationMessage creates validation feedback message.
// Uses LLM if available, falls back to structural format.
func (a *App) buildAgentProposalValidationMessageWithLLM(ctx context.Context, tenantID, userID string, fields map[string]string) string {
	if len(fields) == 0 {
		return "Proposal belum bisa disimpan karena validasi gagal."
	}

	msg := a.askLLMForMessage(ctx, tenantID, userID, orchestrator.ProposalValidationPrompt(), orchestrator.ProposalValidationUserContext(fields))
	if msg != "" {
		return msg
	}

	// Fallback to structural message
	return orchestrator.ProposalValidationFallbackMessage(fields)
}
