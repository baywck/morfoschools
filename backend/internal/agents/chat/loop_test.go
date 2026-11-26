package chat

import (
	"context"
	"strings"
	"testing"
)

// scriptedLLM returns a pre-scripted response per StreamWithTools call and
// records the messages and tools it was given each round.
type scriptedLLM struct {
	responses []LLMResponse
	calls     [][]Message
	tools     [][]ToolSpec
}

func (l *scriptedLLM) StreamWithTools(_ context.Context, messages []Message, tools []ToolSpec, _ float64, _ int, onDelta func(string) error, _ func(string) error) (LLMResponse, error) {
	l.calls = append(l.calls, messages)
	l.tools = append(l.tools, tools)
	resp := l.responses[len(l.calls)-1]
	if resp.Content != "" && onDelta != nil {
		_ = onDelta(resp.Content)
	}
	return resp, nil
}

// stubRegistry advertises one tool and records/answers executions.
type stubRegistry struct {
	executed []ToolCall
	result   string
	execErr  error
}

func (r *stubRegistry) Specs(Request) []ToolSpec {
	return []ToolSpec{{Name: "use_skill", Description: "load", Parameters: map[string]any{"type": "object"}}}
}

func (r *stubRegistry) Execute(_ context.Context, _ Request, call ToolCall) (ToolResult, error) {
	r.executed = append(r.executed, call)
	if r.execErr != nil {
		return ToolResult{}, r.execErr
	}
	return ToolResult{ToolCallID: call.ID, Content: r.result}, nil
}

func TestRunTurnExecutesToolThenReturnsFinalAnswer(t *testing.T) {
	llm := &scriptedLLM{responses: []LLMResponse{
		{ToolCalls: []ToolCall{{ID: "call_1", Name: "use_skill", Arguments: `{"skill_name":"kisi-kisi"}`}}},
		{Content: "Slot 1 · Bilangan · C3 · Pilihan Ganda"},
	}}
	reg := &stubRegistry{result: "SKILL BODY"}
	var streamed strings.Builder

	resp, err := RunTurn(context.Background(), llm, reg, Request{Message: "buat kisi-kisi"}, 0.7, 0,
		func(d string) error { streamed.WriteString(d); return nil },
		func(string) error { return nil },
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "Slot 1 · Bilangan · C3 · Pilihan Ganda" {
		t.Fatalf("unexpected final content: %q", resp.Content)
	}
	// The user must only see the final answer, not the (empty) tool-deciding round.
	if streamed.String() != "Slot 1 · Bilangan · C3 · Pilihan Ganda" {
		t.Fatalf("unexpected streamed content: %q", streamed.String())
	}
	if len(reg.executed) != 1 || reg.executed[0].Name != "use_skill" {
		t.Fatalf("expected one use_skill execution, got %#v", reg.executed)
	}
	if len(llm.calls) != 2 {
		t.Fatalf("expected 2 model rounds, got %d", len(llm.calls))
	}
	// The second round must carry the assistant tool-call message and the tool
	// result (skill body) appended after the original prompt.
	second := llm.calls[1]
	var sawAssistantCall, sawToolResult bool
	for _, m := range second {
		if m.Role == "assistant" && len(m.ToolCalls) == 1 && m.ToolCalls[0].ID == "call_1" {
			sawAssistantCall = true
		}
		if m.Role == "tool" && m.ToolCallID == "call_1" && m.Content == "SKILL BODY" {
			sawToolResult = true
		}
	}
	if !sawAssistantCall {
		t.Fatalf("second round missing assistant tool-call message: %#v", second)
	}
	if !sawToolResult {
		t.Fatalf("second round missing tool result with skill body: %#v", second)
	}
}

func TestRunTurnNoToolsReturnsImmediately(t *testing.T) {
	llm := &scriptedLLM{responses: []LLMResponse{{Content: "halo juga"}}}
	resp, err := RunTurn(context.Background(), llm, NewSkillRegistry(), Request{Message: "halo"}, 0.7, 0,
		func(string) error { return nil }, func(string) error { return nil })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "halo juga" {
		t.Fatalf("unexpected content: %q", resp.Content)
	}
	if len(llm.calls) != 1 {
		t.Fatalf("expected exactly 1 round for a no-tool answer, got %d", len(llm.calls))
	}
}

func TestRunTurnSurfacesToolErrorToModel(t *testing.T) {
	llm := &scriptedLLM{responses: []LLMResponse{
		{ToolCalls: []ToolCall{{ID: "call_1", Name: "use_skill", Arguments: `{"skill_name":"nope"}`}}},
		{Content: "maaf, skill tidak ada"},
	}}
	reg := &stubRegistry{execErr: context.DeadlineExceeded}

	_, err := RunTurn(context.Background(), llm, reg, Request{Message: "x"}, 0.7, 0,
		func(string) error { return nil }, func(string) error { return nil })
	if err != nil {
		t.Fatalf("tool error must not abort the turn, got %v", err)
	}
	second := llm.calls[1]
	var toolMsg string
	for _, m := range second {
		if m.Role == "tool" {
			toolMsg = m.Content
		}
	}
	if !strings.HasPrefix(toolMsg, "ERROR: ") {
		t.Fatalf("expected tool error surfaced as tool result, got %q", toolMsg)
	}
}

func TestRunTurnForcesFinalAnswerAfterToolBudget(t *testing.T) {
	// Model keeps calling tools every round; RunTurn must eventually force a
	// tool-free final round and return its answer.
	toolResp := LLMResponse{ToolCalls: []ToolCall{{ID: "c", Name: "use_skill", Arguments: "{}"}}}
	responses := make([]LLMResponse, 0, maxToolRounds+1)
	for i := 0; i < maxToolRounds; i++ {
		responses = append(responses, toolResp)
	}
	responses = append(responses, LLMResponse{Content: "jawaban akhir"})
	llm := &scriptedLLM{responses: responses}
	reg := &stubRegistry{result: "body"}

	resp, err := RunTurn(context.Background(), llm, reg, Request{Message: "x"}, 0.7, 0,
		func(string) error { return nil }, func(string) error { return nil })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.Content != "jawaban akhir" {
		t.Fatalf("expected forced final answer, got %q", resp.Content)
	}
	if len(llm.calls) != maxToolRounds+1 {
		t.Fatalf("expected %d rounds, got %d", maxToolRounds+1, len(llm.calls))
	}
	// The final (forced) round must be sent with no tools.
	if last := llm.tools[len(llm.tools)-1]; last != nil {
		t.Fatalf("final forced round must have no tools, got %#v", last)
	}
	// It must carry the exhaustion notice so the model reports partial
	// progress instead of claiming completion.
	finalMsgs := llm.calls[len(llm.calls)-1]
	var sawNotice bool
	for _, m := range finalMsgs {
		if m.Role == "system" && strings.Contains(m.Content, "habis") {
			sawNotice = true
		}
	}
	if !sawNotice {
		t.Fatal("final forced round missing tool-budget exhaustion notice")
	}
}
