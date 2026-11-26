package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	chatagent "morfoschools/backend/internal/agents/chat"
	"morfoschools/backend/internal/platform/airuntime"
)

// toolExecutionStore is the durable claim/complete surface the audited runtime
// needs, extracted as an interface so failure paths are unit-testable without
// a database.
type toolExecutionStore interface {
	Claim(ctx context.Context, key airuntime.ToolExecutionKey) (airuntime.ToolExecutionRecord, bool, error)
	Complete(ctx context.Context, key airuntime.ToolExecutionKey, status, resultContent, errorCode string) error
}

// auditedToolRegistry wraps only statically-declared mutation tools. Tool
// selection remains entirely with the LLM; this layer performs deterministic
// idempotency and lifecycle recording after a typed call exists.
type auditedToolRegistry struct {
	next   chatagent.ToolRegistry
	store  toolExecutionStore
	logger *slog.Logger
	// mutations counts mutations durably committed during this turn (fresh
	// executions and replays of already-executed calls). The stream handler
	// reads it on turn failure to tell the user — truthfully — that partial
	// changes are already saved. Tool execution is sequential per turn, so a
	// plain int is safe.
	mutations *int
	// appLinks collects every /app/... URL that tool results actually returned
	// this turn. Only the backend mints these (kisiKisiViewLink and friends), so
	// this is the authoritative set of links the answer is allowed to contain —
	// see verifyAnswerLinks.
	appLinks *[]string
}

func (r auditedToolRegistry) recordMutation() {
	if r.mutations != nil {
		*r.mutations++
	}
}

// recordAppLinks harvests backend-minted links out of a tool result so the
// handler can later tell them apart from links the model invented.
func (r auditedToolRegistry) recordAppLinks(content string) {
	if r.appLinks == nil {
		return
	}
	*r.appLinks = append(*r.appLinks, appLinkPattern.FindAllString(content, -1)...)
}

func (r auditedToolRegistry) Specs(req chatagent.Request) []chatagent.ToolSpec {
	return r.next.Specs(req)
}

func (r auditedToolRegistry) Execute(ctx context.Context, req chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	spec, found := findToolSpec(r.next.Specs(req), call.Name)
	if !found || !spec.Mutating {
		return r.next.Execute(ctx, req, call)
	}
	if strings.TrimSpace(call.ID) == "" {
		return chatagent.ToolResult{}, fmt.Errorf("mutation tool call missing id")
	}
	key := airuntime.ToolExecutionKey{
		TenantID: req.TenantID, UserID: req.UserID, SessionID: req.SessionID,
		ToolCallID: call.ID, ToolName: call.Name, RequestID: req.RequestID,
		ArgumentsHash: airuntime.HashToolArguments(call.Arguments),
	}
	record, claimed, err := r.store.Claim(ctx, key)
	if err != nil {
		return chatagent.ToolResult{}, err
	}
	if !claimed {
		if record.ArgumentsHash != key.ArgumentsHash {
			return chatagent.ToolResult{}, airuntime.ErrToolCallConflict
		}
		switch record.Status {
		case "executed", "rejected":
			if record.Status == "executed" {
				r.recordMutation()
				r.recordAppLinks(record.ResultContent)
			}
			return chatagent.ToolResult{ToolCallID: call.ID, Content: record.ResultContent, Outcome: record.Status}, nil
		case "executing":
			return chatagent.ToolResult{}, airuntime.ErrToolExecutionInProgress
		default:
			return chatagent.ToolResult{}, fmt.Errorf("previous tool execution failed: %s", record.ErrorCode)
		}
	}

	result, execErr := r.next.Execute(ctx, req, call)
	status := "executed"
	errorCode := ""
	if execErr != nil {
		status = "failed"
		errorCode = "execution_failed"
	} else if result.Outcome == "rejected" {
		status = "rejected"
	} else {
		r.recordMutation()
		r.recordAppLinks(result.Content)
	}
	if completeErr := r.store.Complete(context.WithoutCancel(ctx), key, status, result.Content, errorCode); completeErr != nil {
		if execErr != nil {
			return chatagent.ToolResult{}, errors.Join(execErr, completeErr)
		}
		// The domain mutation already committed (with its own domain audit row).
		// Returning an error here would tell the model the save failed and invite
		// a retry under a NEW tool_call_id — bypassing idempotency and duplicating
		// the mutation. Surface the successful result; the lifecycle row stays
		// 'executing' and is reconciled by the stale-claim takeover in Claim.
		if r.logger != nil {
			r.logger.Error("ai tool execution complete-record failed after successful mutation",
				"tool", call.Name, "sessionId", req.SessionID, "toolCallId", call.ID, "error", completeErr)
		}
		return result, nil
	}
	return result, execErr
}

func findToolSpec(specs []chatagent.ToolSpec, name string) (chatagent.ToolSpec, bool) {
	for _, spec := range specs {
		if spec.Name == name {
			return spec, true
		}
	}
	return chatagent.ToolSpec{}, false
}
