package orchestrator

import "encoding/json"

type ProposalPayload struct {
	Workflow Workflow         `json:"workflow"`
	Args     json.RawMessage  `json:"args"`
	Preview  string           `json:"preview"`
	Result   *json.RawMessage `json:"result,omitempty"`
}
