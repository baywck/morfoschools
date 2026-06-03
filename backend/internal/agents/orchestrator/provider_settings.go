package orchestrator

import (
	"encoding/json"
	"slices"
	"strings"
)

type ModelInfo struct {
	ID string `json:"id"`
}

func ValidateProviderRequest(baseURL, apiKey string) map[string]string {
	fields := map[string]string{}
	if strings.TrimSpace(baseURL) == "" {
		fields["baseUrl"] = "AI Base URL is required"
	}
	if strings.TrimSpace(apiKey) == "" {
		fields["apiKey"] = "API Key is required"
	}
	if strings.TrimSpace(baseURL) != "" && !(strings.HasPrefix(baseURL, "http://") || strings.HasPrefix(baseURL, "https://")) {
		fields["baseUrl"] = "Base URL must start with http:// or https://"
	}
	return fields
}

func ParseModels(raw []byte) []ModelInfo {
	var models []ModelInfo
	_ = json.Unmarshal(raw, &models)
	if models == nil {
		return []ModelInfo{}
	}
	return models
}

func ChooseDefaultModel(selected string, models []ModelInfo) string {
	selected = strings.TrimSpace(selected)
	if selected != "" {
		for _, m := range models {
			if m.ID == selected {
				return selected
			}
		}
	}
	if len(models) > 0 {
		return models[0].ID
	}
	return selected
}

func FilterModelIDs(ids []string, models []ModelInfo) []ModelInfo {
	allowed := map[string]bool{}
	for _, m := range models {
		allowed[m.ID] = true
	}
	out := []ModelInfo{}
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" && allowed[id] && !seen[id] {
			out = append(out, ModelInfo{ID: id})
			seen[id] = true
		}
	}
	return out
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
