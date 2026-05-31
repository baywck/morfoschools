package blueprint

type SlotDraftJSONOutput struct {
	Topic string      `json:"topic"`
	Slots []SlotDraft `json:"slots"`
}
