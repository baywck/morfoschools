package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// ErrEmptyProviderResponse signals that the provider returned a 2xx response
// with a body that could not be parsed into any choices (commonly an empty
// body). Callers may retry this transient condition.
var ErrEmptyProviderResponse = errors.New("empty provider response")

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content,omitempty"`
}

type Provider struct {
	Scope        string
	BaseURL      string
	APIKey       string
	DefaultModel string
	Models       []ModelInfo
}

type Response struct {
	Choices []struct {
		Message struct {
			Role    string `json:"role"`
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
	if maxTokens <= 0 {
		maxTokens = 1200
	}
	body := map[string]any{"model": model, "messages": messages, "temperature": temperature, "max_tokens": maxTokens}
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
		"requestBodyJSON": json.RawMessage(jsonBody),
	})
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
		if !errors.Is(callErr, ErrEmptyProviderResponse) || ctx.Err() != nil {
			return nil, callErr
		}
	}
	return nil, lastErr
}

func newAIDebugID() string {
	return fmt.Sprintf("%d", time.Now().UnixNano())
}

func DoChatRequest(httpReq *http.Request) (*Response, error) {
	return doChatRequest(httpReq, "", 0)
}

func doChatRequest(httpReq *http.Request, debugID string, attempt int) (*Response, error) {
	started := time.Now()
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(httpReq)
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
		return nil, fmt.Errorf("provider status %d", resp.StatusCode)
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
		parsed := &Response{Choices: []struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{{Message: struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		}{Role: "assistant", Content: content.String()}}}, Usage: usage}
		writeAIDebugDump(debugID, attempt, "parsed_stream_response", map[string]any{"usage": parsed.Usage, "content": content.String()})
		return parsed, nil
	}
	err = fmt.Errorf("%w: %s", ErrEmptyProviderResponse, string(respBody[:minInt(len(respBody), 200)]))
	writeAIDebugDump(debugID, attempt, "parse_error", map[string]any{"error": err.Error()})
	return nil, err
}

func writeAIDebugDump(debugID string, attempt int, kind string, payload any) {
	if debugID == "" || strings.ToLower(strings.TrimSpace(os.Getenv("AI_DEBUG_DUMP"))) != "true" {
		return
	}
	dir := strings.TrimSpace(os.Getenv("AI_DEBUG_DUMP_DIR"))
	if dir == "" {
		dir = "/tmp/morfoschools-ai-debug"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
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
