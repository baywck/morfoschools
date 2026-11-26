package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrEmptyProviderResponse signals that the provider returned a 2xx response
// with a body that could not be parsed into any choices (commonly an empty
// body). Callers may retry this transient condition.
var ErrEmptyProviderResponse = errors.New("empty provider response")

// ProviderStatusError signals that the provider returned a non-2xx HTTP
// status. Gateways in front of LLMs commonly return transient 429/5xx under
// load; callers may retry when Retryable() is true.
type ProviderStatusError struct {
	StatusCode int
	Body       string
}

func (e *ProviderStatusError) Error() string {
	return fmt.Sprintf("provider status %d", e.StatusCode)
}

// Retryable reports whether this status is commonly transient (rate limiting
// or upstream/gateway failure) rather than a permanent request problem.
//
// Some OpenAI-compatible gateways mislabel a failed upstream forwarding call
// as a generic 400 invalid_request_error instead of a 5xx (observed: body
// contains "Upstream request failed"). That is a transient gateway/model
// outage, not a malformed request on our side, so it is retried too — but
// only on that specific signal, so a genuinely malformed 400 (bad schema,
// bad parameter) still fails fast instead of retry-storming.
func (e *ProviderStatusError) Retryable() bool {
	switch e.StatusCode {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	}
	if e.StatusCode >= 500 {
		return true
	}
	if e.StatusCode == http.StatusBadRequest && looksLikeUpstreamForwardingFailure(e.Body) {
		return true
	}
	return false
}

func looksLikeUpstreamForwardingFailure(body string) bool {
	lower := strings.ToLower(body)
	return strings.Contains(lower, "upstream") && strings.Contains(lower, "failed")
}

// IsRetryableProviderError reports whether a transient-looking provider error
// (empty response body, or a retryable HTTP status such as 429/5xx) is worth
// retrying. Non-retryable statuses (4xx auth/validation errors) are not.
func IsRetryableProviderError(err error) bool {
	if errors.Is(err, ErrEmptyProviderResponse) {
		return true
	}
	var statusErr *ProviderStatusError
	if errors.As(err, &statusErr) {
		return statusErr.Retryable()
	}
	return false
}

// ProviderError represents a structured error from the provider with a code
// and user-friendly message. Used for cases where we want to provide more
// context than a generic error.
type ProviderError struct {
	Code    string
	Message string
}

func (e *ProviderError) Error() string {
	return e.Message
}

type Message struct {
	Role string `json:"role"`
	// Content is intentionally NOT omitempty: an assistant message carrying
	// tool_calls has empty content, and several OpenAI-compatible gateways
	// strictly require the "content" key to be present (even as "") rather
	// than absent.
	Content string `json:"content"`
	// ToolCalls is set on an assistant message that requests tool execution.
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	// ToolCallID links a role:"tool" message back to the assistant tool call it
	// answers.
	ToolCallID string `json:"tool_call_id,omitempty"`
}

// ToolCall is an OpenAI-compatible function tool call emitted by the model.
type ToolCall struct {
	ID       string           `json:"id,omitempty"`
	Type     string           `json:"type,omitempty"` // always "function" for now
	Function ToolCallFunction `json:"function"`
}

type ToolCallFunction struct {
	Name string `json:"name,omitempty"`
	// Arguments is a JSON-encoded string (may arrive in fragments while streaming).
	Arguments string `json:"arguments,omitempty"`
}

// streamToolCallDelta is a single tool_calls fragment in a streamed chunk. The
// provider sends the id/name once and streams function.arguments in pieces,
// correlated across chunks by Index.
type streamToolCallDelta struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type Provider struct {
	Scope        string
	BaseURL      string
	APIKey       string
	DefaultModel string
	Models       []ModelInfo
}

type StreamMetrics struct {
	FirstEventMs             int64  `json:"firstEventMs,omitempty"`
	FirstContentMs           int64  `json:"firstContentMs,omitempty"`
	PreludeEventCount        int    `json:"preludeEventCount,omitempty"`
	ReasoningPreludeCount    int    `json:"reasoningPreludeCount,omitempty"`
	EmptyContentPreludeCount int    `json:"emptyContentPreludeCount,omitempty"`
	ReportedModel            string `json:"reportedModel,omitempty"`
}

type Response struct {
	StreamMetrics StreamMetrics    `json:"-"`
	Choices       []ResponseChoice `json:"choices"`
	Usage         struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

type ResponseChoice struct {
	Message      ResponseMessage `json:"message"`
	FinishReason string          `json:"finish_reason"`
}

type ResponseMessage struct {
	Role      string     `json:"role"`
	Content   string     `json:"content"`
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
}

func FetchModels(ctx context.Context, baseURL, apiKey string) ([]ModelInfo, map[string]string, error) {
	if err := ResolveProviderBaseURLHost(baseURL, nil); err != nil {
		return nil, map[string]string{"baseUrl": err.Error()}, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", strings.TrimRight(baseURL, "/")+"/models", nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, map[string]string{"baseUrl": "Could not connect to provider /models"}, nil
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, map[string]string{"apiKey": fmt.Sprintf("Provider rejected credentials or URL (status %d)", resp.StatusCode)}, nil
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, map[string]string{"baseUrl": "Provider /models did not return valid JSON"}, nil
	}
	models := []ModelInfo{}
	for _, m := range parsed.Data {
		if strings.TrimSpace(m.ID) != "" {
			models = append(models, ModelInfo{ID: strings.TrimSpace(m.ID)})
		}
	}
	if len(models) == 0 {
		return nil, map[string]string{"baseUrl": "Provider returned no models"}, nil
	}
	return models, nil, nil
}

func Chat(ctx context.Context, provider Provider, messages []Message) (*Response, error) {
	return ChatWithOptions(ctx, provider, messages, 0.4, 1200, nil)
}

func ChatWithOptions(ctx context.Context, provider Provider, messages []Message, temperature float64, maxTokens int, extra map[string]any) (*Response, error) {
	if err := ResolveProviderBaseURLHost(provider.BaseURL, nil); err != nil {
		return nil, err
	}
	model := provider.DefaultModel
	if model == "" && len(provider.Models) > 0 {
		model = provider.Models[0].ID
	}
	if model == "" {
		model = "MORFOSCHOOLS"
	}
	body := map[string]any{"model": model, "messages": messages, "temperature": temperature}
	if maxTokens > 0 {
		body["max_tokens"] = maxTokens
	}
	for k, v := range extra {
		body[k] = v
	}
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	url := strings.TrimRight(provider.BaseURL, "/") + "/chat/completions"
	debugID := newAIDebugID()
	writeAIDebugDump(debugID, 0, "request", map[string]any{
		"url":             url,
		"providerScope":   provider.Scope,
		"model":           model,
		"messageCount":    len(messages),
		"requestBytes":    len(jsonBody),
		"temperature":     temperature,
		"maxTokens":       maxTokens,
		"extra":           extra,
		"messages":        messages,
		"promptText":      formatPromptForDebug(messages),
		"requestBodyJSON": json.RawMessage(jsonBody),
	})
	writeAIDebugPrompt(debugID, messages)
	// Some providers (notably reasoning models behind an OpenAI-compatible
	// proxy) intermittently return a 2xx response with an empty body. That is
	// a transient failure, not a malformed request, so retry a couple of times
	// before surfacing the error to the caller.
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		httpReq, reqErr := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(jsonBody))
		if reqErr != nil {
			writeAIDebugDump(debugID, attempt+1, "request_error", map[string]any{"error": reqErr.Error()})
			return nil, reqErr
		}
		httpReq.Header.Set("Content-Type", "application/json")
		httpReq.Header.Set("Authorization", "Bearer "+provider.APIKey)
		resp, callErr := doChatRequest(httpReq, debugID, attempt+1)
		if callErr == nil {
			return resp, nil
		}
		lastErr = callErr
		if !IsRetryableProviderError(callErr) || ctx.Err() != nil {
			return nil, callErr
		}
		if attempt < 2 {
			if err := sleepBeforeProviderRetry(ctx, attempt); err != nil {
				return nil, err
			}
		}
	}
	return nil, lastErr
}

func StreamChatWithOptions(ctx context.Context, provider Provider, messages []Message, temperature float64, maxTokens int, extra map[string]any, onDelta func(string) error, onReasoningDelta func(string) error) (*Response, error) {
	if err := ResolveProviderBaseURLHost(provider.BaseURL, nil); err != nil {
		return nil, err
	}
	model := provider.DefaultModel
	if model == "" && len(provider.Models) > 0 {
		model = provider.Models[0].ID
	}
	if model == "" {
		model = "MORFOSCHOOLS"
	}
	body := map[string]any{"model": model, "messages": messages, "temperature": temperature, "stream": true}
	if maxTokens > 0 {
		body["max_tokens"] = maxTokens
	}
	for k, v := range extra {
		body[k] = v
	}
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	url := strings.TrimRight(provider.BaseURL, "/") + "/chat/completions"
	debugID := newAIDebugID()
	writeAIDebugDump(debugID, 0, "stream_request", map[string]any{
		"url":             url,
		"providerScope":   provider.Scope,
		"model":           model,
		"messageCount":    len(messages),
		"requestBytes":    len(jsonBody),
		"temperature":     temperature,
		"maxTokens":       maxTokens,
		"extra":           extra,
		"messages":        messages,
		"promptText":      formatPromptForDebug(messages),
		"requestBodyJSON": json.RawMessage(jsonBody),
	})
	writeAIDebugPrompt(debugID, messages)

	httpReq, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(jsonBody))
	if err != nil {
		writeAIDebugDump(debugID, 1, "stream_request_error", map[string]any{"error": err.Error()})
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpReq.Header.Set("Accept-Encoding", "identity")
	httpReq.Header.Set("Cache-Control", "no-cache")
	httpReq.Header.Set("Authorization", "Bearer "+provider.APIKey)
	return doStreamChatRequest(httpReq, debugID, onDelta, onReasoningDelta)
}

func doStreamChatRequest(httpReq *http.Request, debugID string, onDelta func(string) error, onReasoningDelta func(string) error) (*Response, error) {
	started := time.Now()
	client := &http.Client{
		Timeout:   aiChatHTTPTimeout(),
		Transport: aiChatTransport,
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		writeAIDebugDump(debugID, 1, "stream_transport_error", map[string]any{"error": err.Error(), "durationMs": time.Since(started).Milliseconds()})
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		writeAIDebugDump(debugID, 1, "stream_raw_error", map[string]any{"statusCode": resp.StatusCode, "durationMs": time.Since(started).Milliseconds(), "headers": safeResponseHeaders(resp.Header), "body": string(body)})
		return nil, &ProviderStatusError{StatusCode: resp.StatusCode, Body: string(body)}
	}

	var content strings.Builder
	metrics := StreamMetrics{FirstEventMs: -1, FirstContentMs: -1}
	var usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	}
	var finishReason string
	toolAcc := map[int]*ToolCall{}
	var toolOrder []int
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 || !bytes.HasPrefix(line, []byte("data: ")) {
			continue
		}
		payload := bytes.TrimSpace(bytes.TrimPrefix(line, []byte("data: ")))
		if bytes.Equal(payload, []byte("[DONE]")) {
			break
		}
		if metrics.FirstEventMs < 0 {
			metrics.FirstEventMs = time.Since(started).Milliseconds()
		}
		var parsed struct {
			Model   string `json:"model"`
			Choices []struct {
				Delta struct {
					Content          string                `json:"content"`
					Reasoning        string                `json:"reasoning"`
					ReasoningContent string                `json:"reasoning_content"`
					ToolCalls        []streamToolCallDelta `json:"tool_calls"`
				} `json:"delta"`
				Message struct {
					Content          string                `json:"content"`
					Reasoning        string                `json:"reasoning"`
					ReasoningContent string                `json:"reasoning_content"`
					ToolCalls        []streamToolCallDelta `json:"tool_calls"`
				} `json:"message"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
				TotalTokens      int `json:"total_tokens"`
			} `json:"usage"`
		}
		if json.Unmarshal(payload, &parsed) != nil {
			continue
		}
		if parsed.Model != "" && metrics.ReportedModel == "" {
			metrics.ReportedModel = parsed.Model
		}
		if parsed.Usage.TotalTokens > 0 {
			usage = parsed.Usage
		}
		if len(parsed.Choices) == 0 {
			metrics.PreludeEventCount++
			metrics.EmptyContentPreludeCount++
			continue
		}
		choice := parsed.Choices[0]
		if choice.FinishReason != "" {
			finishReason = choice.FinishReason
		}
		for _, frag := range append(choice.Delta.ToolCalls, choice.Message.ToolCalls...) {
			acc, ok := toolAcc[frag.Index]
			if !ok {
				acc = &ToolCall{Type: "function"}
				toolAcc[frag.Index] = acc
				toolOrder = append(toolOrder, frag.Index)
			}
			if frag.ID != "" {
				acc.ID = frag.ID
			}
			if frag.Type != "" {
				acc.Type = frag.Type
			}
			if frag.Function.Name != "" {
				acc.Function.Name = frag.Function.Name
			}
			acc.Function.Arguments += frag.Function.Arguments
		}
		reasoningDelta := choice.Delta.Reasoning + choice.Delta.ReasoningContent + choice.Message.Reasoning + choice.Message.ReasoningContent
		delta := choice.Delta.Content + choice.Message.Content
		if reasoningDelta != "" {
			if onReasoningDelta != nil {
				if err := onReasoningDelta(reasoningDelta); err != nil {
					writeAIDebugDump(debugID, 1, "stream_reasoning_delta_error", map[string]any{"error": err.Error(), "streamMetrics": metrics, "durationMs": time.Since(started).Milliseconds()})
					return nil, err
				}
			}
		}
		if delta == "" {
			metrics.PreludeEventCount++
			if reasoningDelta != "" {
				metrics.ReasoningPreludeCount++
			} else {
				metrics.EmptyContentPreludeCount++
			}
			continue
		}
		if metrics.FirstContentMs < 0 {
			metrics.FirstContentMs = time.Since(started).Milliseconds()
		}
		content.WriteString(delta)
		if onDelta != nil {
			if err := onDelta(delta); err != nil {
				writeAIDebugDump(debugID, 1, "stream_delta_error", map[string]any{"error": err.Error(), "streamMetrics": metrics, "durationMs": time.Since(started).Milliseconds()})
				return nil, err
			}
		}
	}
	if err := scanner.Err(); err != nil {
		writeAIDebugDump(debugID, 1, "stream_read_error", map[string]any{"error": err.Error(), "durationMs": time.Since(started).Milliseconds()})
		return nil, err
	}
	streamContent := content.String()
	toolCalls := assembleToolCalls(toolAcc, toolOrder)
	// A tool-call turn legitimately streams empty content, so only treat empty
	// output as a transient failure when no tool calls were produced either.
	if strings.TrimSpace(streamContent) == "" && len(toolCalls) == 0 {
		err := fmt.Errorf("%w: empty stream content", ErrEmptyProviderResponse)
		writeAIDebugDump(debugID, 1, "stream_empty_content", map[string]any{"error": err.Error(), "usage": usage, "durationMs": time.Since(started).Milliseconds()})
		return nil, err
	}
	parsed := &Response{StreamMetrics: metrics, Choices: []ResponseChoice{{
		Message:      ResponseMessage{Role: "assistant", Content: streamContent, ToolCalls: toolCalls},
		FinishReason: finishReason,
	}}, Usage: usage}
	writeAIDebugDump(debugID, 1, "stream_done", map[string]any{"usage": parsed.Usage, "streamMetrics": metrics, "content": streamContent, "toolCalls": toolCalls, "durationMs": time.Since(started).Milliseconds(), "finishReason": finishReason})
	return parsed, nil
}

// assembleToolCalls flattens the streamed tool-call accumulator into an ordered
// slice (ascending by chunk index), dropping any fragment that never received a
// function name.
func assembleToolCalls(acc map[int]*ToolCall, order []int) []ToolCall {
	if len(acc) == 0 {
		return nil
	}
	indexes := append([]int(nil), order...)
	sort.Ints(indexes)
	out := make([]ToolCall, 0, len(indexes))
	for _, idx := range indexes {
		tc := acc[idx]
		if tc == nil || strings.TrimSpace(tc.Function.Name) == "" {
			continue
		}
		out = append(out, *tc)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func sleepBeforeProviderRetry(ctx context.Context, attempt int) error {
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

func newAIDebugID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

// aiChatTransport bounds how long we wait for a provider to *start*
// responding, without capping how long a generation may then stream for.
//
// Client.Timeout alone cannot express that: it covers the whole request, so
// it has to be generous (10 min) for long answers — which means a provider
// that accepts the TCP connection and then goes silent hangs us for the full
// 10 minutes. The browser gives up long before that, cancelling the request
// context, so the failure surfaces as "context canceled" and the SSE error
// event is written to a client that has already left. The user just sees the
// stream stop.
//
// ResponseHeaderTimeout bounds time-to-first-header (a provider sends these
// before generating any tokens, so this is unrelated to answer length), and
// an explicit dialer bounds TCP connect — the zero-value dialer this
// Transport would otherwise use has no connect timeout at all.
var aiChatTransport = &http.Transport{
	Proxy: http.ProxyFromEnvironment,
	DialContext: (&net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext,
	ResponseHeaderTimeout: 60 * time.Second,
	DisableCompression:    true,
}

func aiChatHTTPTimeout() time.Duration {
	value := strings.TrimSpace(os.Getenv("AI_CHAT_HTTP_TIMEOUT_SECONDS"))
	if value == "" {
		return 10 * time.Minute
	}
	seconds, err := strconv.Atoi(value)
	if err != nil || seconds <= 0 {
		return 10 * time.Minute
	}
	return time.Duration(seconds) * time.Second
}

func DoChatRequest(httpReq *http.Request) (*Response, error) {
	return doChatRequest(httpReq, "", 0)
}

func doChatRequest(httpReq *http.Request, debugID string, attempt int) (*Response, error) {
	started := time.Now()
	resp, err := (&http.Client{Timeout: aiChatHTTPTimeout(), Transport: aiChatTransport}).Do(httpReq)
	if err != nil {
		writeAIDebugDump(debugID, attempt, "transport_error", map[string]any{"error": err.Error(), "durationMs": time.Since(started).Milliseconds()})
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		writeAIDebugDump(debugID, attempt, "read_error", map[string]any{"statusCode": resp.StatusCode, "error": err.Error(), "durationMs": time.Since(started).Milliseconds()})
		return nil, err
	}
	writeAIDebugDump(debugID, attempt, "raw_response", map[string]any{
		"statusCode":    resp.StatusCode,
		"durationMs":    time.Since(started).Milliseconds(),
		"responseBytes": len(respBody),
		"headers":       safeResponseHeaders(resp.Header),
		"body":          string(respBody),
	})
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &ProviderStatusError{StatusCode: resp.StatusCode, Body: string(respBody)}
	}
	jsonBody2 := respBody
	if idx := bytes.Index(jsonBody2, []byte("data: [DONE]")); idx > 0 {
		jsonBody2 = bytes.TrimSpace(jsonBody2[:idx])
	}
	if idx := bytes.Index(jsonBody2, []byte("\ndata: ")); idx > 0 {
		jsonBody2 = bytes.TrimSpace(jsonBody2[:idx])
	}
	var direct Response
	if json.Unmarshal(jsonBody2, &direct) == nil && len(direct.Choices) > 0 {
		if strings.TrimSpace(direct.Choices[0].Message.Content) == "" && len(direct.Choices[0].Message.ToolCalls) == 0 {
			err = fmt.Errorf("%w: empty choice content", ErrEmptyProviderResponse)
			writeAIDebugDump(debugID, attempt, "empty_choice_content", map[string]any{"error": err.Error(), "usage": direct.Usage, "choices": direct.Choices})
			return nil, err
		}
		writeAIDebugDump(debugID, attempt, "parsed_response", map[string]any{"usage": direct.Usage, "choices": direct.Choices})
		return &direct, nil
	}
	if bytes.Contains(respBody, []byte("data: ")) {
		var content strings.Builder
		var usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			TotalTokens      int `json:"total_tokens"`
		}
		for _, line := range bytes.Split(respBody, []byte("\n")) {
			line = bytes.TrimSpace(line)
			if !bytes.HasPrefix(line, []byte("data: ")) || bytes.Equal(line, []byte("data: [DONE]")) {
				continue
			}
			var parsed struct {
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
					Message struct {
						Content string `json:"content"`
					} `json:"message"`
					FinishReason string `json:"finish_reason"`
				} `json:"choices"`
				Usage struct {
					PromptTokens     int `json:"prompt_tokens"`
					CompletionTokens int `json:"completion_tokens"`
					TotalTokens      int `json:"total_tokens"`
				} `json:"usage"`
			}
			if json.Unmarshal(bytes.TrimPrefix(line, []byte("data: ")), &parsed) != nil {
				continue
			}
			if len(parsed.Choices) > 0 {
				content.WriteString(parsed.Choices[0].Delta.Content)
				content.WriteString(parsed.Choices[0].Message.Content)
			}
			if parsed.Usage.TotalTokens > 0 {
				usage = parsed.Usage
			}
		}
		streamContent := content.String()
		if strings.TrimSpace(streamContent) == "" {
			err = fmt.Errorf("%w: empty stream content", ErrEmptyProviderResponse)
			writeAIDebugDump(debugID, attempt, "empty_stream_content", map[string]any{"error": err.Error(), "usage": usage})
			return nil, err
		}
		parsed := &Response{Choices: []ResponseChoice{{
			Message: ResponseMessage{Role: "assistant", Content: streamContent},
		}}, Usage: usage}
		writeAIDebugDump(debugID, attempt, "parsed_stream_response", map[string]any{"usage": parsed.Usage, "content": streamContent})
		return parsed, nil
	}
	err = fmt.Errorf("%w: %s", ErrEmptyProviderResponse, string(respBody[:minInt(len(respBody), 200)]))
	writeAIDebugDump(debugID, attempt, "parse_error", map[string]any{"error": err.Error()})
	return nil, err
}

func writeAIDebugDump(debugID string, attempt int, kind string, payload any) {
	dir, ok := aiDebugDumpDir()
	if debugID == "" || !ok {
		return
	}
	body := map[string]any{
		"debugId": debugID,
		"attempt": attempt,
		"kind":    kind,
		"time":    time.Now().UTC().Format(time.RFC3339Nano),
		"payload": payload,
	}
	b, err := json.MarshalIndent(body, "", "  ")
	if err != nil {
		return
	}
	name := fmt.Sprintf("%s-%02d-%s.json", debugID, attempt, sanitizeDebugFilePart(kind))
	_ = os.WriteFile(filepath.Join(dir, name), b, 0o600)
}

func writeAIDebugPrompt(debugID string, messages []Message) {
	dir, ok := aiDebugDumpDir()
	if debugID == "" || !ok {
		return
	}
	_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("%s-00-prompt.md", debugID)), []byte(formatPromptForDebug(messages)), 0o600)
}

func aiDebugDumpDir() (string, bool) {
	if strings.ToLower(strings.TrimSpace(os.Getenv("AI_DEBUG_DUMP"))) != "true" {
		return "", false
	}
	dir := strings.TrimSpace(os.Getenv("AI_DEBUG_DUMP_DIR"))
	if dir == "" {
		dir = "/tmp/morfoschools-ai-debug"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", false
	}
	return dir, true
}

func formatPromptForDebug(messages []Message) string {
	var b strings.Builder
	for i, message := range messages {
		b.WriteString("## Message ")
		b.WriteString(fmt.Sprintf("%02d", i+1))
		b.WriteString(" — ")
		b.WriteString(message.Role)
		b.WriteString("\n\n")
		b.WriteString(message.Content)
		b.WriteString("\n\n")
	}
	return b.String()
}

func safeResponseHeaders(headers http.Header) map[string][]string {
	out := map[string][]string{}
	for key, values := range headers {
		lower := strings.ToLower(key)
		if strings.Contains(lower, "authorization") || strings.Contains(lower, "key") || strings.Contains(lower, "token") || strings.Contains(lower, "cookie") {
			out[key] = []string{"<redacted>"}
			continue
		}
		out[key] = values
	}
	return out
}

func sanitizeDebugFilePart(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var b strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
			continue
		}
		b.WriteByte('_')
	}
	if b.Len() == 0 {
		return "dump"
	}
	return b.String()
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
