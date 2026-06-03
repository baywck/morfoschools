package app

import (
	"context"
	"encoding/json"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

func (a *App) validatePendingBlueprintCreateSlotsProposal(ctx context.Context, tenantID, userID string, workflow orchestrator.Workflow, raw json.RawMessage) map[string]string {
	if !orchestrator.ShouldValidateCreateBlueprintSlotsProposal(workflow) {
		return nil
	}
	var args agentCreateBlueprintSlotsArgs
	if err := orchestrator.DecodeJSONBytes(raw, &args); err != nil {
		return orchestrator.UnreadableProposalFields()
	}
	return a.blueprintAgentWorkflowService().ValidateCreateBlueprintSlots(ctx, tenantID, userID, toBlueprintModuleCreateSlotsArgs(args))
}

func (a *App) blueprintProposalValidationMessage(ctx context.Context, tenantID, userID string, fields map[string]string) string {
	msg := a.askLLMForMessage(ctx, tenantID, userID, orchestrator.ProposalValidationPrompt(), orchestrator.ProposalValidationUserContext(fields))
	if msg != "" {
		return msg
	}
	return orchestrator.ProposalValidationFailureMessage(fields)
}
