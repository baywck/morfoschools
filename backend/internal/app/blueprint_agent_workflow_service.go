package app

import (
	"context"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

func (a *App) blueprintAgentWorkflowService() blueprintsmodule.AgentWorkflowService {
	return blueprintsmodule.AgentWorkflowService{
		DB: a.db,
		CanWriteExam: func(ctx context.Context, tenantID, userID, examID string) bool {
			return a.agentCanWriteExam(ctx, tenantID, userID, examID)
		},
		ValidateSlot: func(ctx context.Context, tenantID string, payload blueprintdomain.SlotPayload) map[string]string {
			return blueprintsmodule.ValidateTenantKisiKisiPayload(ctx, a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, payload)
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
