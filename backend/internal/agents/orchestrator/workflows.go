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

func ActiveExamEntityID(active map[string]string) string {
	return ActiveExamID(active)
}

func NormalizeWorkflowEntityID(entityID, fallbackID string) string {
	return DefaultEntityID(entityID, fallbackID)
}

func NormalizeCreateExamType(examType string) string {
	return DefaultCreateExamType(examType)
}

func WorkflowFromIntent(intent, workflow string) Workflow {
	out := Workflow(workflow)
	if out == "" && intent == string(WorkflowCreateExam) {
		out = WorkflowCreateExam
	}
	if out == "" && intent == string(WorkflowEditExam) {
		out = WorkflowEditExam
	}
	if out == "" && intent == string(WorkflowCreateExamSection) {
		out = WorkflowCreateExamSection
	}
	return out
}

func CreateExamWorkflowNames() (intent string, workflow string) {
	value := string(WorkflowCreateExam)
	return value, value
}

func DefaultEntityID(current, fallback string) string {
	if current == "" {
		return fallback
	}
	return current
}

func DefaultCreateExamType(examType string) string {
	if examType == "" {
		return "quiz"
	}
	return examType
}

func IsExamProposalWorkflow(workflow Workflow) bool {
	return workflow == WorkflowCreateExam || workflow == WorkflowEditExam || workflow == WorkflowCreateExamSection
}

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
