package blueprints

import (
	"context"
	"fmt"
	"strings"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	"morfoschools/backend/internal/domain/questions"
)

type AgentCreateBlueprintSlotsArgs struct {
	ExamID      string                         `json:"examId"`
	Topic       string                         `json:"topic,omitempty"`
	Slots       []questions.BlueprintSlotDraft `json:"slots"`
	Warnings    []string                       `json:"warnings,omitempty"`
	CPStatus    string                         `json:"cpStatus,omitempty"`
	CPSource    string                         `json:"cpSource,omitempty"`
	Confirmable bool                           `json:"confirmable"`
}

type AgentEditBlueprintSlotArgs struct {
	SlotID      string                      `json:"slotId"`
	Instruction string                      `json:"instruction,omitempty"`
	Before      blueprintdomain.SlotPayload `json:"before"`
	After       blueprintdomain.SlotPayload `json:"after"`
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

func (s AgentWorkflowService) PrepareEditBlueprintSlotCommand(ctx context.Context, tenantID, userID string, args AgentEditBlueprintSlotArgs) (AgentEditBlueprintSlotCommand, error) {
	parent, err := ResolveExamSlotParent(ctx, s.DB, args.SlotID)
	if err != nil {
		return AgentEditBlueprintSlotCommand{}, fmt.Errorf("slot not found")
	}
	if s.CanWriteExam != nil && !s.CanWriteExam(ctx, tenantID, userID, parent.ExamID) {
		return AgentEditBlueprintSlotCommand{}, fmt.Errorf("exam write access required")
	}
	if s.ValidateSlot != nil {
		if fields := s.ValidateSlot(ctx, tenantID, args.After); len(fields) > 0 {
			return AgentEditBlueprintSlotCommand{}, fmt.Errorf("invalid kisi-kisi update")
		}
	}
	return AgentEditBlueprintSlotCommand{TenantID: tenantID, SlotID: args.SlotID, After: args.After}, nil
}

func (s AgentWorkflowService) ExecuteEditBlueprintSlot(ctx context.Context, tenantID, userID string, args AgentEditBlueprintSlotArgs) (AgentEditBlueprintSlotResult, error) {
	cmd, err := s.PrepareEditBlueprintSlotCommand(ctx, tenantID, userID, args)
	if err != nil {
		return AgentEditBlueprintSlotResult{}, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return AgentEditBlueprintSlotResult{}, err
	}
	defer tx.Rollback()
	result, err := ExecuteAgentEditBlueprintSlot(ctx, tx, cmd)
	if err != nil {
		return AgentEditBlueprintSlotResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return AgentEditBlueprintSlotResult{}, err
	}
	return result, nil
}

func (s AgentWorkflowService) ExecuteEditBlueprintSlots(ctx context.Context, tenantID, userID string, items []AgentEditBlueprintSlotArgs) (AgentEditBlueprintSlotsResult, error) {
	commands := make([]AgentEditBlueprintSlotCommand, 0, len(items))
	for _, item := range items {
		cmd, err := s.PrepareEditBlueprintSlotCommand(ctx, tenantID, userID, item)
		if err != nil {
			return AgentEditBlueprintSlotsResult{}, err
		}
		commands = append(commands, cmd)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return AgentEditBlueprintSlotsResult{}, err
	}
	defer tx.Rollback()
	result, err := ExecuteAgentEditBlueprintSlots(ctx, tx, commands)
	if err != nil {
		return AgentEditBlueprintSlotsResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return AgentEditBlueprintSlotsResult{}, err
	}
	return result, nil
}
