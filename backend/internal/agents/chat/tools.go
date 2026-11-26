package chat

import (
	"context"
	"fmt"
)

// ToolSpec is a single tool advertised to the model. Parameters is a JSON Schema
// object describing the tool's arguments.
type ToolSpec struct {
	Name        string
	Description string
	Parameters  any
	// Mutating is static tool metadata, never inferred from user text. Runtime
	// adapters use it for idempotency and durable execution auditing.
	Mutating bool
}

// ToolCall is a tool invocation emitted by the model.
type ToolCall struct {
	ID        string
	Name      string
	Arguments string // JSON-encoded arguments
}

// ToolResult is the outcome of executing a ToolCall, fed back to the model as a
// role:"tool" message.
type ToolResult struct {
	ToolCallID string
	Content    string
	// Outcome is empty/executed for success or rejected for deterministic
	// authorization, validation, or state-policy refusal.
	Outcome string
}

// ToolRegistry advertises the tools available for a turn and executes them. The
// registry — not the backend — is the only thing the model routes through; the
// model alone decides which tools to call. Implementations must be safe to call
// concurrently across sessions.
type ToolRegistry interface {
	// Specs returns the tools available for this request, in a stable order.
	Specs(req Request) []ToolSpec
	// Execute runs a single tool call. A returned error is surfaced to the model
	// as the tool result content so it can recover; it does not abort the turn.
	Execute(ctx context.Context, req Request, call ToolCall) (ToolResult, error)
}

// CompositeRegistry fans a turn's tools out across several registries: the pure
// skill registry plus, e.g., DB-backed read/mutation tools wired from the app
// layer. Execution is routed to the registry that advertises the called tool.
type CompositeRegistry struct {
	registries []ToolRegistry
}

func NewCompositeRegistry(registries ...ToolRegistry) CompositeRegistry {
	return CompositeRegistry{registries: registries}
}

func (c CompositeRegistry) Specs(req Request) []ToolSpec {
	var out []ToolSpec
	seen := map[string]bool{}
	for _, r := range c.registries {
		if r == nil {
			continue
		}
		for _, spec := range r.Specs(req) {
			// A duplicate tool name across registries would silently route every
			// call to the first registry — a wiring bug. Fail loudly instead.
			if seen[spec.Name] {
				panic("chat: duplicate tool name across registries: " + spec.Name)
			}
			seen[spec.Name] = true
			out = append(out, spec)
		}
	}
	return out
}

func (c CompositeRegistry) Execute(ctx context.Context, req Request, call ToolCall) (ToolResult, error) {
	for _, r := range c.registries {
		if r == nil {
			continue
		}
		for _, spec := range r.Specs(req) {
			if spec.Name == call.Name {
				return r.Execute(ctx, req, call)
			}
		}
	}
	return ToolResult{}, fmt.Errorf("unknown tool %q", call.Name)
}

// noopRegistry is used when a turn runs without any tools.
type noopRegistry struct{}

func (noopRegistry) Specs(Request) []ToolSpec { return nil }

func (noopRegistry) Execute(context.Context, Request, ToolCall) (ToolResult, error) {
	return ToolResult{}, nil
}
