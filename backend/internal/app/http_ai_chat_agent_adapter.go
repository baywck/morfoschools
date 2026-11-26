package app

import (
	"context"
	"os"
	"strings"
	"time"

	chatagent "morfoschools/backend/internal/agents/chat"
	"morfoschools/backend/internal/platform/ai"
	"morfoschools/backend/internal/platform/airuntime"
)

// aiChatStreamMaxAttempts bounds retries when the provider returns a
// transient error (empty response, or a retryable 429/5xx status) before any
// output has been forwarded to the client. Tool-calling turns make several
// provider round trips per turn, so each round gets its own retry budget;
// sized generously since observed free-tier model capacity can intermittently
// fail a large fraction of calls.
const aiChatStreamMaxAttempts = 5

type appChatLLM struct {
	app      *App
	auth     *AuthContext
	tenantID string
	model    string // override model from request, empty means use provider default
}

func (l appChatLLM) Complete(ctx context.Context, messages []chatagent.Message, temperature float64, maxTokens int) (chatagent.LLMResponse, error) {
	provider, err := l.app.resolveAIProvider(ctx, l.auth, l.tenantID)
	if err != nil {
		return chatagent.LLMResponse{}, err
	}
	resp, err := l.app.callLLMWithProviderOptions(ctx, provider, toPlatformAIMessages(messages), temperature, maxTokens, nil)
	if err != nil {
		return chatagent.LLMResponse{}, err
	}
	if len(resp.Choices) == 0 {
		return chatagent.LLMResponse{}, ai.ErrEmptyProviderResponse
	}
	content := strings.TrimSpace(resp.Choices[0].Message.Content)
	if content == "" {
		return chatagent.LLMResponse{}, ai.ErrEmptyProviderResponse
	}
	return chatagent.LLMResponse{Content: content, Tokens: resp.Usage.TotalTokens}, nil
}

func (l appChatLLM) StreamWithTools(ctx context.Context, messages []chatagent.Message, tools []chatagent.ToolSpec, temperature float64, maxTokens int, onDelta func(string) error, onReasoningDelta func(string) error) (chatagent.LLMResponse, error) {
	provider, err := l.app.resolveAIProvider(ctx, l.auth, l.tenantID)
	if err != nil {
		return chatagent.LLMResponse{}, err
	}

	// Override model if specified in request
	if l.model != "" {
		provider.DefaultModel = l.model
	}

	// Debug log model being used
	logModel := provider.DefaultModel
	if logModel == "" && len(provider.Models) > 0 {
		logModel = provider.Models[0].ID
	}
	if logModel == "" {
		logModel = "MORFOSCHOOLS"
	}
	l.app.logger.Info("ai_chat_stream_model", "model", logModel, "base_url", provider.BaseURL, "toolCount", len(tools))

	platformMessages := toPlatformAIMessages(messages)
	opts := fastChatProviderOptions()
	if providerTools := toProviderTools(tools); len(providerTools) > 0 {
		opts["tools"] = providerTools
		opts["tool_choice"] = "auto"
	}

	// Some OpenAI-compatible providers intermittently end a 2xx stream with no
	// content. That is transient, so retry the whole call — but only while no
	// CONTENT has been forwarded to the client, since the answer stream cannot
	// be rewound once the user has seen partial content. Reasoning deltas do
	// not block a retry: they render as disposable "thinking" output, and with
	// a reasoning-capable model nearly every round forwards reasoning before
	// any transient 429/5xx can arrive — blocking on them disabled retry
	// exactly when it was needed most.
	var lastErr error
	for attempt := 0; attempt < aiChatStreamMaxAttempts; attempt++ {
		forwardedContent := false
		wrapDelta := func(delta string) error {
			if delta != "" {
				forwardedContent = true
			}
			return onDelta(delta)
		}
		wrapReasoning := func(delta string) error {
			return onReasoningDelta(delta)
		}
		resp, err := ai.StreamChatWithOptions(ctx, provider, platformMessages, temperature, maxTokens, opts, wrapDelta, wrapReasoning)
		if err == nil {
			if len(resp.Choices) == 0 {
				return chatagent.LLMResponse{}, ai.ErrEmptyProviderResponse
			}
			content := strings.TrimSpace(resp.Choices[0].Message.Content)
			toolCalls := toChatAgentToolCalls(resp.Choices[0].Message.ToolCalls)
			// A tool-call round legitimately has empty content; only treat a
			// response with neither content nor tool calls as an empty response.
			if content == "" && len(toolCalls) == 0 {
				return chatagent.LLMResponse{}, ai.ErrEmptyProviderResponse
			}
			return chatagent.LLMResponse{Content: content, ToolCalls: toolCalls, Tokens: resp.Usage.TotalTokens, StreamMetrics: toChatStreamMetrics(resp.StreamMetrics)}, nil
		}
		lastErr = err
		if !shouldRetryStreamError(err, forwardedContent, ctx.Err()) {
			return chatagent.LLMResponse{}, err
		}
		if attempt < aiChatStreamMaxAttempts-1 {
			if waitErr := sleepBeforeStreamRetry(ctx, attempt); waitErr != nil {
				return chatagent.LLMResponse{}, waitErr
			}
		}
	}
	return chatagent.LLMResponse{}, lastErr
}

// shouldRetryStreamError reports whether a transient provider error (empty
// response, or a retryable HTTP status such as 429/5xx) can be safely
// retried: only when no answer CONTENT was forwarded to the client yet — the
// answer stream cannot be rewound once the user has seen partial content —
// and the caller's context is still live. Forwarded reasoning deltas do not
// count: they are disposable "thinking" output. Tool-calling turns make
// several provider round trips per turn, so a single transient 5xx must not
// fail the whole turn.
func shouldRetryStreamError(err error, forwardedContent bool, ctxErr error) bool {
	return ai.IsRetryableProviderError(err) && !forwardedContent && ctxErr == nil
}

func sleepBeforeStreamRetry(ctx context.Context, attempt int) error {
	delay := time.Duration(attempt+1) * 250 * time.Millisecond
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func toChatStreamMetrics(metrics ai.StreamMetrics) chatagent.StreamMetrics {
	return chatagent.StreamMetrics{
		FirstEventMs:             metrics.FirstEventMs,
		FirstContentMs:           metrics.FirstContentMs,
		PreludeEventCount:        metrics.PreludeEventCount,
		ReasoningPreludeCount:    metrics.ReasoningPreludeCount,
		EmptyContentPreludeCount: metrics.EmptyContentPreludeCount,
		ReportedModel:            metrics.ReportedModel,
	}
}

func fastChatProviderOptions() map[string]any {
	// Let model think deeply without artificial constraints.
	// Only include reasoning_effort if explicitly set via env.
	opts := map[string]any{}
	if effort := envString("AI_CHAT_REASONING_EFFORT", ""); effort != "" {
		opts["reasoning_effort"] = effort
	}
	return opts
}

func envString(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}

func toPlatformAIMessages(messages []chatagent.Message) []ai.Message {
	out := make([]ai.Message, 0, len(messages))
	for _, msg := range messages {
		m := ai.Message{Role: msg.Role, Content: msg.Content, ToolCallID: msg.ToolCallID}
		for _, tc := range msg.ToolCalls {
			m.ToolCalls = append(m.ToolCalls, ai.ToolCall{
				ID:       tc.ID,
				Type:     "function",
				Function: ai.ToolCallFunction{Name: tc.Name, Arguments: tc.Arguments},
			})
		}
		out = append(out, m)
	}
	return out
}

func toProviderTools(tools []chatagent.ToolSpec) []map[string]any {
	if len(tools) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		fn := map[string]any{"name": t.Name, "description": t.Description}
		if t.Parameters != nil {
			fn["parameters"] = t.Parameters
		}
		out = append(out, map[string]any{"type": "function", "function": fn})
	}
	return out
}

func toChatAgentToolCalls(calls []ai.ToolCall) []chatagent.ToolCall {
	if len(calls) == 0 {
		return nil
	}
	out := make([]chatagent.ToolCall, 0, len(calls))
	for _, c := range calls {
		out = append(out, chatagent.ToolCall{ID: c.ID, Name: c.Function.Name, Arguments: c.Function.Arguments})
	}
	return out
}

func toChatAgentMessages(messages []airuntime.MessageRow) []chatagent.Message {
	out := make([]chatagent.Message, 0, len(messages))
	for _, msg := range messages {
		out = append(out, chatagent.Message{Role: msg.Role, Content: msg.Content})
	}
	return out
}

func reverseMessageRows(messages []airuntime.MessageRow) []airuntime.MessageRow {
	out := make([]airuntime.MessageRow, len(messages))
	for i := range messages {
		out[len(messages)-1-i] = messages[i]
	}
	return out
}
