package blueprint

import "strings"

func CanHandle(req Request) bool {
	lower := strings.ToLower(req.Message + " " + req.Route + " " + req.Shadow.Route)
	if strings.Contains(lower, "kisi") || strings.Contains(lower, "blueprint") {
		return true
	}
	if strings.Contains(lower, "elemen cp") || strings.Contains(lower, "capaian pembelajaran") || strings.Contains(lower, "indikator soal") {
		return true
	}
	if req.ExamID != "" {
		if strings.Contains(lower, "slot") || isProposalRequest(strings.ToLower(req.Message)) || isShortAcceptance(strings.ToLower(req.Message)) {
			return true
		}
	}
	return false
}

func Classify(req Request) Mode {
	lower := strings.ToLower(req.Message)
	if isConfirmRequest(lower) {
		return ModeConfirm
	}
	if isDeleteRequest(lower) {
		return ModeDiscuss
	}
	if isAuditRequest(lower) {
		return ModeAudit
	}
	if isProposalRequest(lower) {
		if isEditRequest(lower) {
			return ModeEditProposal
		}
		return ModeCreateProposal
	}
	if isEditRequest(lower) {
		return ModeReviseDraft
	}
	if isDraftRequest(lower) {
		return ModeDraft
	}
	return ModeDiscuss
}

func isConfirmRequest(lower string) bool {
	return strings.Contains(lower, "konfirmasi") || strings.Contains(lower, "approve") || strings.Contains(lower, "setujui")
}

func isDeleteRequest(lower string) bool {
	return strings.Contains(lower, "hapus") || strings.Contains(lower, "delete")
}

func isAuditRequest(lower string) bool {
	verbs := []string{"audit", "periksa", "cek", "check", "validasi", "pastikan"}
	targets := []string{"kisi", "blueprint", "slot", "parameter"}
	return containsAny(lower, verbs) && containsAny(lower, targets)
}

func isProposalRequest(lower string) bool {
	return strings.Contains(lower, "proposal") || strings.Contains(lower, "simpan") || strings.Contains(lower, "ajukan") || strings.Contains(lower, "masukkan")
}

func isEditRequest(lower string) bool {
	return strings.Contains(lower, "revisi") || strings.Contains(lower, "perbaiki") || strings.Contains(lower, "ubah") || strings.Contains(lower, "edit") || strings.Contains(lower, "ganti")
}

func isDraftRequest(lower string) bool {
	return strings.Contains(lower, "buatkan") || strings.Contains(lower, "buat") || strings.Contains(lower, "generate") || strings.Contains(lower, "lanjutkan") || strings.Contains(lower, "lanjut") || strings.Contains(lower, "draft")
}

func mentionsExistingSlot(lower string) bool {
	return strings.Contains(lower, "slot ") || strings.Contains(lower, "nomor ") || strings.Contains(lower, "nomer ") || strings.Contains(lower, "no. ")
}

func containsAny(s string, needles []string) bool {
	for _, needle := range needles {
		if strings.Contains(s, needle) {
			return true
		}
	}
	return false
}
