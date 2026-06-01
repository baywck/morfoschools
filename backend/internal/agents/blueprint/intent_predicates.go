package blueprint

import "strings"

func IsDraftSaveRequest(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	if !(strings.Contains(lower, "simpan") || strings.Contains(lower, "save") || strings.Contains(lower, "proposal") || strings.Contains(lower, "ajukan")) {
		return false
	}
	if strings.Contains(lower, "draft ini") || strings.Contains(lower, "draft perbaikan") || strings.Contains(lower, "perbaikan") || strings.Contains(lower, "revisi") {
		return true
	}
	return strings.Contains(lower, "slot") || strings.Contains(lower, "kisi-kisi") || strings.Contains(lower, "kisi kisi")
}

func IsExplicitProposalFallbackCommand(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	if strings.Contains(lower, "buatkan proposal") && (strings.Contains(lower, "slot") || strings.Contains(lower, "kisi-kisi") || strings.Contains(lower, "kisi kisi")) {
		return true
	}
	if !(strings.Contains(lower, "slot") || strings.Contains(lower, "kisi-kisi") || strings.Contains(lower, "kisi kisi")) {
		return false
	}
	if !(strings.Contains(lower, "langsung") || strings.Contains(lower, "sekarang")) {
		return false
	}
	return strings.Contains(lower, "buatkan") || strings.HasPrefix(lower, "buat ") || strings.Contains(lower, " buat ") || strings.Contains(lower, "generate")
}
