package blueprint

import "testing"

func TestSlotPayloadSourceMappingRoundTrip(t *testing.T) {
	stringPtr := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	stringValue := func(v *string) string {
		if v == nil {
			return ""
		}
		return *v
	}

	draft := SlotDraft{
		Position:            3,
		CapaianPembelajaran: "Memahami bilangan bulat",
		ElemenCP:            "Bilangan",
		TujuanPembelajaran:  "Membandingkan bilangan bulat",
		MateriPokok:         "Bilangan bulat",
		CognitiveLevel:      "C2",
		IndikatorSoal:       "Disajikan garis bilangan, siswa menentukan urutan",
		QuestionType:        "multiple_choice",
		Points:              2.5,
	}

	payload := SlotPayloadSourceFromDraft(draft, stringPtr)
	roundTrip := SlotDraftFromPayload(draft.Position, payload, stringValue)

	if roundTrip != draft {
		t.Fatalf("expected draft round-trip to preserve payload, got %#v", roundTrip)
	}
}

func TestSlotSummaryPayloadMapping(t *testing.T) {
	stringPtr := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	stringValue := func(v *string) string {
		if v == nil {
			return ""
		}
		return *v
	}

	summary := SlotSummary{
		ID:                  "slot-1",
		Position:            4,
		CapaianPembelajaran: "Menganalisis data",
		ElemenCP:            "Analisis Data",
		TujuanPembelajaran:  "Membaca diagram batang",
		MateriPokok:         "Diagram",
		CognitiveLevel:      "C4",
		Difficulty:          "medium",
		IndikatorSoal:       "Siswa menyimpulkan informasi dari diagram",
		QuestionType:        "essay",
	}

	payload := SlotPayloadSourceFromSummary(summary, stringPtr)
	roundTrip := SlotSummaryFromPayload(summary.ID, summary.Position, payload, stringValue)

	if roundTrip != summary {
		t.Fatalf("expected summary round-trip to preserve payload, got %#v", roundTrip)
	}
}
