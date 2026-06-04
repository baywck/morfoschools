package blueprint

func NewCreateSlotsProposalArgs[T any](examID string, slots []SlotDraft, mapSlots func([]SlotDraft) []T) (string, bool, []T) {
	return "Draft kisi-kisi yang sudah disetujui", true, mapSlots(slots)
}

func OfficialCPNotReadyWarning() string {
	return "CP resmi belum siap; kisi-kisi wajib diverifikasi manual sebelum dipakai."
}

func ShouldWarnOfficialCPNotReady(status string) bool {
	return status != "ready"
}
