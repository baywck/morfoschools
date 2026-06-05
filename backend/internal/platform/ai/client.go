package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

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
	httpReq, err := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(provider.BaseURL, "/")+"/chat/completions", bytes.NewReader(jsonBody))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+provider.APIKey)
	return DoChatRequest(httpReq)
}

func DoChatRequest(httpReq *http.Request) (*Response, error) {
	resp, err := (&http.Client{Timeout: 60 * time.Second}).Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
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
		return &Response{Choices: []struct {
			Message struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		}{{Message: struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		}{Role: "assistant", Content: content.String()}}}, Usage: usage}, nil
	}
	return nil, fmt.Errorf("failed to parse LLM response: %s", string(respBody[:minInt(len(respBody), 200)]))
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
