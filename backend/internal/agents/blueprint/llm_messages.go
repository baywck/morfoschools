package blueprint

import (
	"encoding/json"

	"morfoschools/backend/internal/platform/ai"
)

func LLMMessages(req LLMRequest) []ai.Message {
	return []ai.Message{
		{Role: "system", Content: req.SystemPrompt},
		{Role: "system", Content: "BlueprintAgentContext JSON: " + mustJSON(req.Context)},
		{Role: "user", Content: req.UserPrompt},
	}
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}
