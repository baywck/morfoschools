package orchestrator

import "strings"

func IsExamMutationCandidate(lower string) bool {
	mutationWords := []string{"buat", "create", "bikin", "buatkan", "membuat", "tambah", "tambahkan", "ubah", "edit", "update", "ganti", "set", "aktifkan", "nonaktifkan", "namanya", "judulnya", "judul"}
	examWords := []string{"exam", "exams", "ujian", "tes", "kuis", "section", "bagian", "sesi", "kisi-kisi", "blueprint"}
	hasMutation := false
	for _, word := range mutationWords {
		if strings.Contains(lower, word) {
			hasMutation = true
			break
		}
	}
	if !hasMutation {
		return false
	}
	for _, word := range examWords {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

func IsExamDeleteIntent(lower string) bool {
	deleteWords := []string{"hapus", "delete", "remove", "buang"}
	examWords := []string{"exam", "exams", "ujian", "tes", "kuis"}
	hasDelete := false
	for _, word := range deleteWords {
		if strings.Contains(lower, word) {
			hasDelete = true
			break
		}
	}
	if !hasDelete {
		return false
	}
	for _, word := range examWords {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

func ClassifyShortReply(msg string) string {
	m := strings.ToLower(strings.TrimSpace(msg))
	affirm := map[string]bool{"ya": true, "iya": true, "y": true, "ok": true, "oke": true, "lanjut": true, "lanjutkan": true, "setuju": true, "benar": true, "betul": true, "simpan": true, "konfirmasi": true, "confirm": true, "save": true}
	if affirm[m] {
		return "affirm"
	}
	reject := map[string]bool{"tidak": true, "nggak": true, "gak": true, "batal": true, "cancel": true, "jangan": true}
	if reject[m] {
		return "reject"
	}
	return ""
}
