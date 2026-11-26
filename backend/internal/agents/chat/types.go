package chat

import "context"

type Message struct {
	Role    string
	Content string
	// ToolCalls is set on an assistant message that requests tool execution.
	ToolCalls []ToolCall
	// ToolCallID links a role:"tool" message to the assistant tool call it answers.
	ToolCallID string
}

type Request struct {
	TenantID          string
	UserID            string
	SessionID         string
	RequestID         string
	Message           string
	Route             string
	ActiveEntities    map[string]string
	ActorContext      any
	SkillCatalog      string
	CompressedContext string
	RecentMessages    []Message
}

type ContextMaintenance struct {
	CompressionAttempted  bool   `json:"compressionAttempted"`
	CompressionStatus     string `json:"compressionStatus"`
	CompressionDurationMs int64  `json:"compressionDurationMs"`
}

type LLM interface {
	Complete(ctx context.Context, messages []Message, temperature float64, maxTokens int) (LLMResponse, error)
}

// StreamingLLM is the user-facing turn transport. It streams assistant content
// and reasoning while also surfacing any tool calls the model decides to make.
type StreamingLLM interface {
	StreamWithTools(ctx context.Context, messages []Message, tools []ToolSpec, temperature float64, maxTokens int, onDelta func(string) error, onReasoning func(string) error) (LLMResponse, error)
}

type StreamMetrics struct {
	FirstEventMs             int64  `json:"firstEventMs,omitempty"`
	FirstContentMs           int64  `json:"firstContentMs,omitempty"`
	PreludeEventCount        int    `json:"preludeEventCount,omitempty"`
	ReasoningPreludeCount    int    `json:"reasoningPreludeCount,omitempty"`
	EmptyContentPreludeCount int    `json:"emptyContentPreludeCount,omitempty"`
	ReportedModel            string `json:"reportedModel,omitempty"`
}

type LLMResponse struct {
	Content       string
	ToolCalls     []ToolCall
	Tokens        int
	StreamMetrics StreamMetrics
}
