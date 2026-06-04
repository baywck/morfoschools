package blueprint

type SlotPayloadSource struct {
	CapaianPembelajaran *string
	ElemenCP            *string
	TujuanPembelajaran  *string
	MateriPokok         *string
	CognitiveLevel      *string
	Difficulty          *string
	IndikatorSoal       *string
	QuestionType        *string
	Points              *float64
}

func SlotPayloadSourceFromDraft(slot SlotDraft, stringPtr func(string) *string) SlotPayloadSource {
	points := slot.Points
	return SlotPayloadSource{CapaianPembelajaran: stringPtr(slot.CapaianPembelajaran), ElemenCP: stringPtr(slot.ElemenCP), TujuanPembelajaran: stringPtr(slot.TujuanPembelajaran), MateriPokok: stringPtr(slot.MateriPokok), CognitiveLevel: stringPtr(slot.CognitiveLevel), IndikatorSoal: stringPtr(slot.IndikatorSoal), QuestionType: stringPtr(slot.QuestionType), Points: &points}
}

func SlotSummaryFromPayload(slotID string, position int, payload SlotPayloadSource, stringValue func(*string) string) SlotSummary {
	return SlotSummary{ID: slotID, Position: position, ElemenCP: stringValue(payload.ElemenCP), CapaianPembelajaran: stringValue(payload.CapaianPembelajaran), TujuanPembelajaran: stringValue(payload.TujuanPembelajaran), MateriPokok: stringValue(payload.MateriPokok), CognitiveLevel: stringValue(payload.CognitiveLevel), Difficulty: stringValue(payload.Difficulty), IndikatorSoal: stringValue(payload.IndikatorSoal), QuestionType: stringValue(payload.QuestionType)}
}

func SlotPayloadSourceFromSummary(slot SlotSummary, stringPtr func(string) *string) SlotPayloadSource {
	return SlotPayloadSource{CapaianPembelajaran: stringPtr(slot.CapaianPembelajaran), ElemenCP: stringPtr(slot.ElemenCP), TujuanPembelajaran: stringPtr(slot.TujuanPembelajaran), MateriPokok: stringPtr(slot.MateriPokok), CognitiveLevel: stringPtr(slot.CognitiveLevel), Difficulty: stringPtr(slot.Difficulty), IndikatorSoal: stringPtr(slot.IndikatorSoal), QuestionType: stringPtr(slot.QuestionType)}
}

func SlotDraftFromPayload(position int, payload SlotPayloadSource, stringValue func(*string) string) SlotDraft {
	points := 0.0
	if payload.Points != nil {
		points = *payload.Points
	}
	return SlotDraft{Position: position, CapaianPembelajaran: stringValue(payload.CapaianPembelajaran), ElemenCP: stringValue(payload.ElemenCP), TujuanPembelajaran: stringValue(payload.TujuanPembelajaran), MateriPokok: stringValue(payload.MateriPokok), CognitiveLevel: stringValue(payload.CognitiveLevel), IndikatorSoal: stringValue(payload.IndikatorSoal), QuestionType: stringValue(payload.QuestionType), Points: points}
}
