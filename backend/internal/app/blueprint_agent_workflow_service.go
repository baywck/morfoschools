package app

import (
	"context"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

func (a *App) blueprintAgentWorkflowService() blueprintsmodule.AgentWorkflowService {
	return blueprintsmodule.AgentWorkflowService{
		DB: a.db,
		CanWriteExam: func(ctx context.Context, tenantID, userID, examID string) bool {
			return a.agentCanWriteExam(ctx, tenantID, userID, examID)
		},
		ValidateSlot: func(ctx context.Context, tenantID string, payload blueprintdomain.SlotPayload) map[string]string {
			return a.validateTenantKisiKisiPayload(ctx, tenantID, fromDomainSlotPayload(payload))
		},
	}
}

func toBlueprintModuleCreateSlotsArgs(args agentCreateBlueprintSlotsArgs) blueprintsmodule.AgentCreateBlueprintSlotsArgs {
	return blueprintsmodule.AgentCreateBlueprintSlotsArgs{
		ExamID:      args.ExamID,
		Topic:       args.Topic,
		Slots:       args.Slots,
		Warnings:    args.Warnings,
		CPStatus:    args.CPStatus,
		CPSource:    args.CPSource,
		Confirmable: args.Confirmable,
	}
}

func fromBlueprintModuleCreateSlotsArgs(args blueprintsmodule.AgentCreateBlueprintSlotsArgs) agentCreateBlueprintSlotsArgs {
	return agentCreateBlueprintSlotsArgs{
		ExamID:      args.ExamID,
		Topic:       args.Topic,
		Slots:       args.Slots,
		Warnings:    args.Warnings,
		CPStatus:    args.CPStatus,
		CPSource:    args.CPSource,
		Confirmable: args.Confirmable,
	}
}

func toBlueprintModuleEditSlotArgs(args agentEditBlueprintSlotArgs) blueprintsmodule.AgentEditBlueprintSlotArgs {
	return blueprintsmodule.AgentEditBlueprintSlotArgs{
		SlotID:      args.SlotID,
		Instruction: args.Instruction,
		Before:      toDomainSlotPayload(args.Before),
		After:       toDomainSlotPayload(args.After),
	}
}
