package curriculum

import (
	"regexp"
	"strings"
)

type IssueSeverity string

const (
	IssueError   IssueSeverity = "error"
	IssueWarning IssueSeverity = "warning"
)

type Issue struct {
	Code     string        `json:"code"`
	Severity IssueSeverity `json:"severity"`
	Field    string        `json:"field,omitempty"`
	Message  string        `json:"message"`
}

type BlueprintSlot struct {
	CapaianPembelajaran string
	ElemenCP            string
	TujuanPembelajaran  string
	MateriPokok         string
	CognitiveLevel      string
	IndikatorSoal       string
	QuestionType        string
}

var bloomKKOByLevel = map[string][]string{
	"C1": {"menyebutkan", "mendefinisikan", "menuliskan", "mengidentifikasi"},
	"C2": {"menjelaskan", "merangkum", "mengklasifikasikan", "membedakan"},
	"C3": {"menggunakan", "melaksanakan", "menerapkan", "menyelesaikan"},
	"C4": {"menganalisis", "membandingkan", "menguraikan", "menelaah", "mengkritisi"},
	"C5": {"menilai", "memutuskan", "mempertahankan", "mengkritik", "menyimpulkan"},
	"C6": {"merancang", "menyusun", "mengonstruksi", "merumuskan", "mengembangkan"},
}

var forbiddenKDPattern = regexp.MustCompile(`(?i)\b(KD|SK|Kompetensi\s+Dasar|Standar\s+Kompetensi)\b|\bKD\s*[0-9]+\.[0-9]+\b`)

func ValidateKurikulumMerdekaBlueprintSlot(slot BlueprintSlot) []Issue {
	var issues []Issue
	fields := map[string]string{
		"capaianPembelajaran": slot.CapaianPembelajaran,
		"elemenCp":            slot.ElemenCP,
		"tujuanPembelajaran":  slot.TujuanPembelajaran,
		"materiPokok":         slot.MateriPokok,
		"indikatorSoal":       slot.IndikatorSoal,
		"cognitiveLevel":      slot.CognitiveLevel,
		"questionType":        slot.QuestionType,
	}
	for field, value := range fields {
		if strings.TrimSpace(value) == "" {
			issues = append(issues, Issue{Code: "required", Severity: IssueError, Field: field, Message: field + " wajib diisi untuk kisi-kisi Kurikulum Merdeka"})
		}
		if forbiddenKDPattern.MatchString(value) {
			issues = append(issues, Issue{Code: "forbidden_kd_sk", Severity: IssueError, Field: field, Message: "Kurikulum Merdeka tidak menggunakan KD/SK; gunakan CP, Elemen CP, dan TP"})
		}
	}
	level := NormalizeCognitiveLevel(slot.CognitiveLevel)
	if level != "" && bloomKKOByLevel[level] == nil {
		issues = append(issues, Issue{Code: "invalid_cognitive_level", Severity: IssueError, Field: "cognitiveLevel", Message: "Level kognitif harus C1-C6"})
	}
	if strings.TrimSpace(slot.IndikatorSoal) != "" && !HasStimulusPhrase(slot.IndikatorSoal) {
		issues = append(issues, Issue{Code: "indicator_missing_stimulus", Severity: IssueError, Field: "indikatorSoal", Message: "Indikator soal wajib menyebut stimulus, misalnya: Disajikan [stimulus], peserta didik dapat ..."})
	}
	if strings.TrimSpace(slot.TujuanPembelajaran) != "" {
		if !hasTPAudience(slot.TujuanPembelajaran) {
			issues = append(issues, Issue{Code: "tp_missing_audience", Severity: IssueError, Field: "tujuanPembelajaran", Message: "TP wajib menyebut Audience, minimal 'Peserta didik'"})
		}
		if !hasAnyBloomKKO(slot.TujuanPembelajaran) {
			issues = append(issues, Issue{Code: "tp_missing_behavior", Severity: IssueError, Field: "tujuanPembelajaran", Message: "TP wajib memuat Behavior berupa KKO yang terukur"})
		}
	}
	if level != "" {
		if !containsKKOForLevel(slot.TujuanPembelajaran, level) {
			issues = append(issues, Issue{Code: "tp_kko_mismatch", Severity: IssueWarning, Field: "tujuanPembelajaran", Message: "KKO pada TP belum tampak selaras dengan level " + level})
		}
		if !containsKKOForLevel(slot.IndikatorSoal, level) {
			issues = append(issues, Issue{Code: "indicator_kko_mismatch", Severity: IssueWarning, Field: "indikatorSoal", Message: "KKO pada indikator belum tampak selaras dengan level " + level})
		}
	}
	if strings.TrimSpace(slot.TujuanPembelajaran) != "" && !hasTPDegree(slot.TujuanPembelajaran) {
		issues = append(issues, Issue{Code: "tp_missing_degree", Severity: IssueWarning, Field: "tujuanPembelajaran", Message: "TP belum memuat Degree/kriteria keberhasilan yang eksplisit, misalnya 'dengan tepat', 'minimal dua', atau 'berdasarkan kriteria ...'"})
	}
	if hasMultipleCompetencyConjunctions(slot.TujuanPembelajaran) {
		issues = append(issues, Issue{Code: "tp_multiple_competencies", Severity: IssueWarning, Field: "tujuanPembelajaran", Message: "Satu TP sebaiknya hanya memuat satu kompetensi; pecah TP bila ada beberapa KKO utama"})
	}
	return issues
}

func NormalizeCognitiveLevel(level string) string {
	level = strings.ToUpper(strings.TrimSpace(level))
	if len(level) >= 2 && level[0] == 'C' && level[1] >= '1' && level[1] <= '6' {
		return level[:2]
	}
	return level
}

func HasStimulusPhrase(s string) bool {
	lower := strings.ToLower(s)
	return strings.Contains(lower, "disajikan") || strings.Contains(lower, "berdasarkan stimulus") || strings.Contains(lower, "berdasarkan wacana") || strings.Contains(lower, "berdasarkan kasus") || strings.Contains(lower, "berdasarkan data")
}

func hasTPAudience(tp string) bool {
	lower := strings.ToLower(tp)
	return strings.Contains(lower, "peserta didik") || strings.Contains(lower, "murid") || strings.Contains(lower, "siswa")
}

func hasAnyBloomKKO(text string) bool {
	lower := strings.ToLower(text)
	for _, verbs := range bloomKKOByLevel {
		for _, verb := range verbs {
			if strings.Contains(lower, verb) {
				return true
			}
		}
	}
	return false
}

func containsKKOForLevel(text, level string) bool {
	verbs := bloomKKOByLevel[NormalizeCognitiveLevel(level)]
	if len(verbs) == 0 {
		return false
	}
	lower := strings.ToLower(text)
	for _, verb := range verbs {
		if strings.Contains(lower, verb) {
			return true
		}
	}
	return false
}

func hasTPDegree(tp string) bool {
	lower := strings.ToLower(tp)
	markers := []string{
		"dengan tepat", "secara tepat", "dengan benar", "secara benar", "dengan logis", "secara logis",
		"dengan kritis", "secara kritis", "minimal ", "paling ", "secara efektif", "yang efektif",
		"berdasarkan kriteria", "berdasarkan prinsip", "berdasarkan nilai", "berdasarkan indikator", "sesuai kriteria", "sesuai prinsip", "sesuai konteks",
	}
	for _, marker := range markers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func hasMultipleCompetencyConjunctions(tp string) bool {
	lower := strings.ToLower(tp)
	count := 0
	for _, verbs := range bloomKKOByLevel {
		for _, verb := range verbs {
			if strings.Contains(lower, verb) {
				count++
			}
		}
	}
	return count > 1 && (strings.Contains(lower, " dan ") || strings.Contains(lower, ","))
}

func HasBlockingIssues(issues []Issue) bool {
	for _, issue := range issues {
		if issue.Severity == IssueError {
			return true
		}
	}
	return false
}
