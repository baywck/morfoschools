package blueprints

import (
	"context"
	"fmt"
	"strings"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	"morfoschools/backend/internal/domain/questions"
)

type AgentCreateBlueprintSlotsArgs struct {
	ExamID      string
	Topic       string
	Slots       []questions.BlueprintSlotDraft
	Warnings    []string
	CPStatus    string
	CPSource    string
	Confirmable bool
}

type AgentWorkflowService struct {
	DB           WorkflowDB
	CanWriteExam func(ctx context.Context, tenantID, userID, examID string) bool
	ValidateSlot func(ctx context.Context, tenantID string, payload blueprintdomain.SlotPayload) map[string]string
}

func (s AgentWorkflowService) ValidateCreateBlueprintSlots(ctx context.Context, tenantID, userID string, args AgentCreateBlueprintSlotsArgs) map[string]string {
	fields := map[string]string{}
	if strings.TrimSpace(args.ExamID) == "" {
		fields["examId"] = "Exam aktif wajib tersedia"
	} else if s.CanWriteExam != nil && !s.CanWriteExam(ctx, tenantID, userID, args.ExamID) {
		fields["examId"] = "Anda tidak punya akses tulis ke exam ini"
	}
	for key, message := range ValidateAgentCreateBlueprintSlots(ctx, s.DB, tenantID, args.ExamID, args.Slots) {
		fields[key] = message
	}
	return fields
}

func (s AgentWorkflowService) AppendCreateBlueprintSlotQualityWarnings(args AgentCreateBlueprintSlotsArgs) AgentCreateBlueprintSlotsArgs {
	input := AppendAgentCreateBlueprintSlotQualityWarnings(AgentCreateBlueprintSlotsPreviewInput{Warnings: args.Warnings, Slots: args.Slots})
	args.Warnings = input.Warnings
	return args
}

func (s AgentWorkflowService) BuildCreateBlueprintSlotsPreview(ctx context.Context, tenantID string, args AgentCreateBlueprintSlotsArgs) string {
	return BuildAgentCreateBlueprintSlotsPreview(ctx, s.DB, tenantID, AgentCreateBlueprintSlotsPreviewInput{
		ExamID:   args.ExamID,
		Topic:    args.Topic,
		CPStatus: args.CPStatus,
		CPSource: args.CPSource,
		Warnings: args.Warnings,
		Slots:    args.Slots,
	})
}

func (s AgentWorkflowService) ExecuteCreateBlueprintSlots(ctx context.Context, tenantID, userID string, args AgentCreateBlueprintSlotsArgs) (string, int, error) {
	if fields := s.ValidateCreateBlueprintSlots(ctx, tenantID, userID, args); len(fields) > 0 {
		return "", 0, fmt.Errorf("invalid blueprint slot proposal")
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", 0, err
	}
	defer tx.Rollback()
	blueprintID, created, err := CreateAgentBlueprintSlots(ctx, tx, tenantID, args.ExamID, args.Slots)
	if err != nil {
		return "", 0, err
	}
	if err := tx.Commit(); err != nil {
		return "", 0, err
	}
	return blueprintID, created, nil
}
