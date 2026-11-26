package chat

import (
	"context"
	"testing"
)

type namedStub struct {
	name     string
	result   string
	executed bool
}

func (s *namedStub) Specs(Request) []ToolSpec { return []ToolSpec{{Name: s.name}} }

func (s *namedStub) Execute(_ context.Context, _ Request, call ToolCall) (ToolResult, error) {
	s.executed = true
	return ToolResult{ToolCallID: call.ID, Content: s.result}, nil
}

func TestCompositeRegistryConcatenatesSpecs(t *testing.T) {
	c := NewCompositeRegistry(&namedStub{name: "a"}, nil, &namedStub{name: "b"})
	specs := c.Specs(Request{})
	if len(specs) != 2 || specs[0].Name != "a" || specs[1].Name != "b" {
		t.Fatalf("unexpected specs: %#v", specs)
	}
}

func TestCompositeRegistryRoutesToOwningRegistry(t *testing.T) {
	a := &namedStub{name: "tool_a", result: "A"}
	b := &namedStub{name: "tool_b", result: "B"}
	c := NewCompositeRegistry(a, b)

	res, err := c.Execute(context.Background(), Request{}, ToolCall{ID: "x", Name: "tool_b"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Content != "B" || !b.executed || a.executed {
		t.Fatalf("routing failed: content=%q aExec=%v bExec=%v", res.Content, a.executed, b.executed)
	}
}

func TestCompositeRegistryUnknownToolErrors(t *testing.T) {
	c := NewCompositeRegistry(&namedStub{name: "tool_a"})
	if _, err := c.Execute(context.Background(), Request{}, ToolCall{Name: "missing"}); err == nil {
		t.Fatal("expected error for unknown tool")
	}
}

func TestCompositeRegistryPanicsOnDuplicateToolName(t *testing.T) {
	c := NewCompositeRegistry(&namedStub{name: "same"}, &namedStub{name: "same"})
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on duplicate tool name across registries")
		}
	}()
	c.Specs(Request{})
}
