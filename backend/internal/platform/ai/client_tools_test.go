package ai

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestStreamAssemblesToolCallFragments verifies that tool_calls streamed across
// multiple SSE chunks (id/name once, arguments in pieces) are reassembled into a
// single tool call, and that empty content plus a tool call is NOT treated as an
// empty provider response.
func TestStreamAssemblesToolCallFragments(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		chunks := []string{
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"use_skill","arguments":"{\"skill"}}]}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"_name\":\"kisi-kisi\"}"}}]},"finish_reason":"tool_calls"}]}`,
			`data: [DONE]`,
		}
		for _, c := range chunks {
			_, _ = w.Write([]byte(c + "\n\n"))
		}
	}))
	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}

	resp, err := doStreamChatRequest(req, "", nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Choices) != 1 {
		t.Fatalf("expected 1 choice, got %d", len(resp.Choices))
	}
	calls := resp.Choices[0].Message.ToolCalls
	if len(calls) != 1 {
		t.Fatalf("expected 1 tool call, got %d: %#v", len(calls), calls)
	}
	if calls[0].ID != "call_1" {
		t.Fatalf("expected tool call id call_1, got %q", calls[0].ID)
	}
	if calls[0].Function.Name != "use_skill" {
		t.Fatalf("expected tool name use_skill, got %q", calls[0].Function.Name)
	}
	if got, want := calls[0].Function.Arguments, `{"skill_name":"kisi-kisi"}`; got != want {
		t.Fatalf("reassembled arguments = %q, want %q", got, want)
	}
	if resp.Choices[0].FinishReason != "tool_calls" {
		t.Fatalf("expected finish_reason tool_calls, got %q", resp.Choices[0].FinishReason)
	}
}

// TestStreamDropsToolCallWithoutName ensures a fragment that never receives a
// function name is discarded rather than surfaced as a nameless tool call.
func TestStreamDropsToolCallWithoutName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		chunks := []string{
			`data: {"choices":[{"delta":{"content":"hasil"}}]}`,
			`data: {"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{}"}}]},"finish_reason":"stop"}]}`,
			`data: [DONE]`,
		}
		for _, c := range chunks {
			_, _ = w.Write([]byte(c + "\n\n"))
		}
	}))
	defer server.Close()

	req, err := http.NewRequest(http.MethodPost, server.URL, nil)
	if err != nil {
		t.Fatalf("create request: %v", err)
	}

	resp, err := doStreamChatRequest(req, "", nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(resp.Choices[0].Message.ToolCalls) != 0 {
		t.Fatalf("expected nameless tool call to be dropped, got %#v", resp.Choices[0].Message.ToolCalls)
	}
	if resp.Choices[0].Message.Content != "hasil" {
		t.Fatalf("expected content 'hasil', got %q", resp.Choices[0].Message.Content)
	}
}
