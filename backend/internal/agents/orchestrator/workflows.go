package orchestrator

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

type WorkflowResult struct {
	Workflow Workflow       `json:"workflow"`
	Data     map[string]any `json:"data"`
}
