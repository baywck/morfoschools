package app

import questionsdomain "morfoschools/backend/internal/domain/questions"

type agentCreateBlueprintSlotsArgs struct {
	ExamID      string                               `json:"examId"`
	Topic       string                               `json:"topic,omitempty"`
	Slots       []questionsdomain.BlueprintSlotDraft `json:"slots"`
	Warnings    []string                             `json:"warnings,omitempty"`
	CPStatus    string                               `json:"cpStatus,omitempty"`
	CPSource    string                               `json:"cpSource,omitempty"`
	Confirmable bool                                 `json:"confirmable"`
}
