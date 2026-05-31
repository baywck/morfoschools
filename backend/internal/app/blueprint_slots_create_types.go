package app

type agentCreateBlueprintSlotsArgs struct {
	ExamID      string                    `json:"examId"`
	Topic       string                    `json:"topic,omitempty"`
	Slots       []agentBlueprintSlotDraft `json:"slots"`
	Warnings    []string                  `json:"warnings,omitempty"`
	CPStatus    string                    `json:"cpStatus,omitempty"`
	CPSource    string                    `json:"cpSource,omitempty"`
	Confirmable bool                      `json:"confirmable"`
}
