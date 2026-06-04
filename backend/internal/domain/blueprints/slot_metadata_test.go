package blueprints

import "testing"

func TestSlotPayloadHasMeta_EmptyShortCircuits(t *testing.T) {
	if HasSlotPayloadMetadata(SlotPayload{}) {
		t.Errorf("empty SlotPayload must report no metadata to write")
	}
	one := "C2"
	if !HasSlotPayloadMetadata(SlotPayload{CognitiveLevel: &one}) {
		t.Errorf("setting cognitive level alone must trigger slot writeback")
	}
	tp := "Peserta didik mampu menganalisis fenomena sosial dengan data aktual."
	if !HasSlotPayloadMetadata(SlotPayload{TujuanPembelajaran: &tp}) {
		t.Errorf("setting TP alone must trigger slot writeback")
	}
}
