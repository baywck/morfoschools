package ai

import (
	"fmt"
	"os"
	"strings"
)

func ResolveEnvironmentProvider() (Provider, error) {
	baseURL := strings.TrimRight(os.Getenv("AI_BASE_URL"), "/")
	apiKey := os.Getenv("AI_API_KEY")
	model := os.Getenv("AI_MODEL")
	if model == "" {
		model = "MORFOSCHOOLS"
	}
	if baseURL == "" || apiKey == "" {
		return Provider{}, fmt.Errorf("AI_BASE_URL/AI_API_KEY is not configured")
	}
	return Provider{Scope: "environment", BaseURL: baseURL, APIKey: apiKey, DefaultModel: model, Models: []ModelInfo{{ID: model}}}, nil
}

func DefaultEnvironmentProviderModels() map[string]any {
	return map[string]any{"scope": "environment", "defaultModel": "MORFOSCHOOLS", "models": []ModelInfo{{ID: "MORFOSCHOOLS"}}}
}
