package orchestrator

import "strings"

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
