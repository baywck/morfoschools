package orchestrator

import (
	"regexp"
	"strings"
)

type FallbackCreateExamInput struct {
	Message       string
	RecentContext string
	SubjectName   string
}

type FallbackCreateExamResult struct {
	ExamType     string
	UsesKisiKisi bool
	GradeLevel   string
	SubjectName  string
	Title        string
}

func RecentPlainContext(parts []string) string {
	return strings.Join(parts, "\n")
}

func MatchSubjectName(lower string, names []string) string {
	for _, name := range names {
		if strings.Contains(lower, strings.ToLower(name)) {
			return name
		}
	}
	return ""
}

func FallbackContext(message, recentContext string) string {
	return strings.ToLower(strings.TrimSpace(message + "\n" + recentContext))
}

func BuildFallbackCreateExam(input FallbackCreateExamInput) (FallbackCreateExamResult, bool) {
	combined := strings.TrimSpace(input.Message + "\n" + input.RecentContext)
	lower := strings.ToLower(combined)
	if !IsExamMutationCandidate(strings.ToLower(input.Message)) {
		return FallbackCreateExamResult{}, false
	}
	if !(strings.Contains(lower, "ujian") || strings.Contains(lower, "exam") || strings.Contains(lower, "tes") || strings.Contains(lower, "kuis")) {
		return FallbackCreateExamResult{}, false
	}
	out := FallbackCreateExamResult{ExamType: "quiz", SubjectName: strings.TrimSpace(input.SubjectName)}
	if strings.Contains(lower, "uas") || strings.Contains(lower, "akhir semester") || strings.Contains(lower, "akhir sekolah") || strings.Contains(lower, "kenaikan kelas") || strings.Contains(lower, "pat") || strings.Contains(lower, "sat") || strings.Contains(lower, "sumatif akhir") {
		out.ExamType = "final"
	}
	if strings.Contains(lower, "kisi-kisi") || strings.Contains(lower, "kisi kisi") {
		out.UsesKisiKisi = true
	}
	out.GradeLevel = InferGradeLevel(lower)
	out.Title = BuildFallbackExamTitle(lower, out.SubjectName, out.GradeLevel)
	if strings.TrimSpace(out.Title) == "" || strings.EqualFold(out.Title, "Ujian Baru") {
		return FallbackCreateExamResult{}, false
	}
	return out, true
}

func InferGradeLevel(lower string) string {
	re := regexp.MustCompile(`kelas\s*(\d{1,2})`)
	m := re.FindStringSubmatch(lower)
	if len(m) == 2 {
		return m[1]
	}
	return ""
}

func BuildFallbackExamTitle(lower, subject, gradeLevel string) string {
	subject = strings.TrimSpace(subject)
	grade := ""
	if strings.TrimSpace(gradeLevel) != "" {
		grade = " - Kelas " + strings.TrimSpace(gradeLevel)
	}
	kind := "Ujian"
	if strings.Contains(lower, "akhir sekolah") {
		kind = "Ujian Akhir Sekolah"
	} else if strings.Contains(lower, "kenaikan kelas") || strings.Contains(lower, "pat") || strings.Contains(lower, "sat") || strings.Contains(lower, "sumatif akhir") {
		kind = "Ujian Kenaikan Kelas"
	} else if strings.Contains(lower, "uas") || strings.Contains(lower, "akhir semester") {
		kind = "Ujian Akhir Semester"
	}
	if subject != "" {
		return strings.TrimSpace(kind + " " + subject + grade)
	}
	return strings.TrimSpace(kind + grade)
}
