package orchestrator

import (
	"slices"
	"strings"

	"morfoschools/backend/internal/platform/ai"
)

type ModelInfo = ai.ModelInfo

func ValidateProviderRequest(baseURL, apiKey string) map[string]string {
	return ai.ValidateProviderRequest(baseURL, apiKey)
}

func ParseModels(raw []byte) []ModelInfo {
	return ai.ParseModels(raw)
}

func ChooseDefaultModel(selected string, models []ModelInfo) string {
	return ai.ChooseDefaultModel(selected, models)
}

func FilterModelIDs(ids []string, models []ModelInfo) []ModelInfo {
	return ai.FilterModelIDs(ids, models)
}

func SanitizeRoleSlugs(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, role := range in {
		role = strings.TrimSpace(role)
		if role != "" && !seen[role] {
			out = append(out, role)
			seen[role] = true
		}
	}
	return out
}

func RolesIntersect(allowed, current []string) bool {
	for _, role := range current {
		if slices.Contains(allowed, role) {
			return true
		}
	}
	return false
}
