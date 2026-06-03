package orchestrator

import "strings"

func ContainsDeleteWord(lower string) bool {
	return strings.Contains(lower, "hapus")
}

func ContainsCreateWord(lower string) bool {
	return strings.Contains(lower, "buat")
}

func IsGenericCreateExamIntent(intent, workflow, title string) bool {
	if intent != string(WorkflowCreateExam) && workflow != string(WorkflowCreateExam) {
		return false
	}
	title = strings.TrimSpace(title)
	return title == "" || strings.EqualFold(title, "Ujian Baru")
}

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

func ExamDeleteDeniedSituation() string {
	return "User ingin menghapus ujian melalui chat"
}

func ExamDeleteDeniedFallback() string {
	return "AI tidak memiliki izin untuk menghapus ujian. Penghapusan harus dilakukan langsung oleh user dari halaman Exams."
}

func ExamDeleteDeniedMessage() string {
	return "Saya tidak bisa menghapus ujian lewat chat. Silakan hapus langsung dari halaman Exams."
}

func ShouldFallbackToExamIntent(extractionErr error, lower string) bool {
	return extractionErr != nil && IsExamMutationCandidate(lower)
}

func ShouldReplaceDiscussionWithFallback(intent IntentResponse, lower string, isGenericCreateExam bool) bool {
	return (IsDiscussionIntent(intent.Intent) || isGenericCreateExam) && ContainsCreateWord(lower)
}

func BlueprintSlotDeleteDeniedMessage() string {
	return "Saya tidak bisa menghapus slot kisi-kisi lewat chat. Untuk duplikasi, hapus slot langsung dari UI atau minta saya membuat proposal edit agar slot duplikat diganti menjadi konten baru."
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

var affirmativeWords = map[string]bool{
	"ya": true, "iya": true, "yup": true, "yep": true, "yes": true,
	"ok": true, "oke": true, "okay": true, "lanjut": true, "lanjutkan": true,
	"jalankan": true, "eksekusi": true, "lakukan": true, "setuju": true, "konfirmasi": true,
	"simpan": true, "save": true,
}

var negativeWords = map[string]bool{
	"tidak": true, "engga": true, "enggak": true, "nggak": true, "ga": true,
	"gak": true, "jangan": true, "batal": true, "batalkan": true, "cancel": true,
	"stop": true, "no": true, "nope": true, "abort": true,
}

func ClassifyShortReply(msg string) string {
	normalized := strings.ToLower(strings.TrimSpace(msg))
	normalized = strings.TrimRight(normalized, ".!?,")
	if normalized == "" {
		return ""
	}
	if IsNaturalApprovalReply(normalized) {
		return "affirm"
	}
	if len(normalized) > 24 {
		return ""
	}
	if affirmativeWords[normalized] {
		return "affirm"
	}
	if negativeWords[normalized] {
		return "deny"
	}
	parts := strings.Fields(normalized)
	if len(parts) > 0 && len(parts) <= 3 {
		if affirmativeWords[parts[0]] {
			return "affirm"
		}
		if negativeWords[parts[0]] {
			return "deny"
		}
	}
	return ""
}

func IsProposalConfirmationMessage(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	confirmWords := map[string]bool{"ya": true, "iya": true, "ok": true, "oke": true, "simpan": true, "confirm": true, "konfirmasi": true, "lanjut": true, "save": true}
	if confirmWords[lower] {
		return true
	}
	return (strings.Contains(lower, "buat") || strings.Contains(lower, "bikin") || strings.Contains(lower, "create")) && (strings.Contains(lower, "ujiannya") || strings.Contains(lower, "examnya") || strings.Contains(lower, "ujianya") || strings.Contains(lower, "exam"))
}

func IsNaturalApprovalReply(normalized string) bool {
	phrases := []string{
		"tidak ada yang perlu dirubah", "tidak ada yang perlu diubah", "nggak ada yang perlu diubah", "ga ada yang perlu diubah",
		"sudah sesuai", "sudah oke", "sudah ok", "sudah benar", "boleh simpan", "oke simpan", "ok simpan",
	}
	for _, phrase := range phrases {
		if strings.Contains(normalized, phrase) {
			return true
		}
	}
	return false
}
