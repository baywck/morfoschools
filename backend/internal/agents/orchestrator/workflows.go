package orchestrator

import "fmt"

// Workflow identifies a pending AI proposal's confirmed backend action.
type Workflow string

const (
	WorkflowCreateExam           Workflow = "create_exam"
	WorkflowEditExam             Workflow = "edit_exam"
	WorkflowCreateExamSection    Workflow = "create_exam_section"
	WorkflowCreateBlueprintSlots Workflow = "create_blueprint_slots"
	WorkflowEditBlueprintSlot    Workflow = "edit_blueprint_slot"
	WorkflowEditBlueprintSlots   Workflow = "edit_blueprint_slots"
)

func NewCreateBlueprintSlotsResult(examID, blueprintID string, created int) WorkflowResult {
	return WorkflowResult{Workflow: WorkflowCreateBlueprintSlots, Data: map[string]any{"examId": examID, "blueprintId": blueprintID, "createdSlots": created}}
}

func NewEditBlueprintSlotResult(slotID, examID, status string) WorkflowResult {
	return WorkflowResult{Workflow: WorkflowEditBlueprintSlot, Data: map[string]any{"slotId": slotID, "examId": examID, "status": status}}
}

func NewEditBlueprintSlotsResult(examID string, updated int) WorkflowResult {
	return WorkflowResult{Workflow: WorkflowEditBlueprintSlots, Data: map[string]any{"examId": examID, "updatedSlots": updated}}
}

func UnsupportedWorkflowError(workflow Workflow) error {
	return fmt.Errorf("unsupported agent workflow: %s", workflow)
}

type WorkflowResult struct {
	Workflow Workflow       `json:"workflow"`
	Data     map[string]any `json:"data"`
}
