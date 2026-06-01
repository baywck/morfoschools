package curriculum

import "strings"

func CPSubjectCodeCandidates(subjectCode, subjectName string) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(v string) {
		v = strings.ToLower(strings.TrimSpace(v))
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}
	code := strings.ToLower(strings.TrimSpace(subjectCode))
	nameSlug := SlugifyCPSubjectName(subjectName)
	add(code)
	add(nameSlug)
	if strings.Contains(code, "kewarganegaraan") || strings.Contains(nameSlug, "pancasila") || strings.Contains(nameSlug, "kewarganegaraan") {
		add("pendidikan-pancasila")
	}
	return out
}

func SlugifyCPSubjectName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}

func CPLevelCodeForGrade(gradeLevel string, phaseForGrade func(string) string) string {
	gradeLevel = strings.ToUpper(strings.TrimSpace(gradeLevel))
	if gradeLevel == "" {
		return ""
	}
	if strings.Contains(gradeLevel, "SMK") {
		return "smk"
	}
	if phaseForGrade != nil && phaseForGrade(gradeLevel) != "" {
		return "sd-sma"
	}
	return ""
}
