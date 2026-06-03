package app

import (
	"context"
	"strings"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
)

// askLLMForMessage is a lightweight LLM call for generating short contextual messages.
// Used when backend needs to communicate with user but must NOT author the message itself.
// Returns the LLM-generated message or a minimal fallback if LLM fails.
func (a *App) askLLMForMessage(ctx context.Context, tenantID, userID, prompt, userContext string) string {
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return ""
	}
	messages := []llmMessage{
		{Role: "system", Content: prompt},
		{Role: "user", Content: userContext},
	}
	resp, err := a.callLLMWithProviderOptions(ctx, provider, messages, 0.3, 500, nil)
	if err != nil || len(resp.Choices) == 0 {
		return ""
	}
	out := orchestrator.TrimmedLLMContent(resp.Choices[0].Message.Content)
	if out == "" {
		return ""
	}
	return out
}

// askLLMForErrorMessage generates a user-facing error/helpful message when an operation fails.
func (a *App) askLLMForErrorMessage(ctx context.Context, tenantID, userID, situation, detail string) string {
	msg := a.askLLMForMessage(ctx, tenantID, userID, orchestrator.ErrorMessagePrompt(), orchestrator.ErrorMessageUserContext(situation, detail))
	if msg == "" {
		return orchestrator.EmptyLLMMessageFallback(orchestrator.ErrorMessageFallback(situation))
	}
	return msg
}
