package orchestrator

import (
	"encoding/json"
	"strings"
)

func IsStaleBlueprintContextClaim(content string) bool {
	lower := strings.ToLower(content)
	return strings.Contains(lower, "existingslotcount: 0") ||
		strings.Contains(lower, "tidak memiliki akses langsung") ||
		strings.Contains(lower, "tidak punya akses langsung") ||
		strings.Contains(lower, "data tidak termuat") ||
		strings.Contains(lower, "tampilkan dulu slot") ||
		strings.Contains(lower, "mengetikkan data slot") ||
		strings.Contains(lower, "menyalin data slot")
}

func TrimmedLLMContent(content string) string {
	return strings.TrimSpace(content)
}

func HasLLMContent(content string) bool {
	return strings.TrimSpace(content) != ""
}

func EmptyScopedSession(sessionID string) bool {
	return strings.TrimSpace(sessionID) == ""
}

func ScopeKeyOrGlobal(scopeKey string) string {
	trimmed := strings.TrimSpace(scopeKey)
	if trimmed == "" {
		return "global"
	}
	return trimmed
}

func TrimmedValue(value string) string {
	return strings.TrimSpace(value)
}

func NormalizeLookupKey(value string) string {
	return strings.TrimSpace(strings.ToLower(value))
}

func HasExamContextStore(examID string, hasDB bool) bool {
	return hasDB && strings.TrimSpace(examID) != ""
}

func HasSessionStore(sessionID string, hasDB bool) bool {
	return hasDB && strings.TrimSpace(sessionID) != ""
}

func LowerMessage(message string) string {
	return strings.ToLower(message)
}

func ScopeQueryValue(raw string) string {
	return strings.TrimSpace(raw)
}

func ActiveExamID(active map[string]string) string {
	if active == nil {
		return ""
	}
	return strings.TrimSpace(active["examId"])
}

func NormalizeMessage(message string) string {
	return strings.TrimSpace(message)
}

func SameTrimmedMessage(a, b string) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

func MinInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func DefaultInt(p *int, fallback int) int {
	if p == nil {
		return fallback
	}
	return *p
}

func StringPtrValue(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func ExamIDFromScopeKey(scopeKey string) (string, bool) {
	scopeKey = strings.TrimSpace(scopeKey)
	if !strings.HasPrefix(scopeKey, "exam:") {
		return "", false
	}
	examID := strings.TrimSpace(strings.TrimPrefix(scopeKey, "exam:"))
	return examID, examID != ""
}

func DecodeJSONBytes(data []byte, out any) error {
	return json.Unmarshal(data, out)
}

func MustJSONBytes(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return b
}

func MustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}

type ChatShadow struct {
	Route          string            `json:"route"`
	ActiveEntities map[string]string `json:"activeEntities"`
}

func IsBlueprintPage(route string, activeEntities map[string]string) bool {
	if strings.Contains(strings.ToLower(route), "kisi-kisi") {
		return strings.TrimSpace(activeEntities["examId"]) != ""
	}
	return false
}

func DeriveScopeKey(active map[string]string) string {
	if len(active) == 0 {
		return "global"
	}
	if examID := strings.TrimSpace(active["examId"]); examID != "" {
		return "exam:" + examID
	}
	if templateID := strings.TrimSpace(active["templateId"]); templateID != "" {
		return "blueprint:" + templateID
	}
	return "global"
}
