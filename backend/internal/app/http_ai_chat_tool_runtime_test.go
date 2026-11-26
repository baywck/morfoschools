package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	chatagent "morfoschools/backend/internal/agents/chat"
	"morfoschools/backend/internal/platform/airuntime"
)

type fakeExecStore struct {
	claimRecord  airuntime.ToolExecutionRecord
	claimClaimed bool
	claimErr     error
	completeErr  error
	completed    []string // statuses recorded
}

func (f *fakeExecStore) Claim(context.Context, airuntime.ToolExecutionKey) (airuntime.ToolExecutionRecord, bool, error) {
	return f.claimRecord, f.claimClaimed, f.claimErr
}

func (f *fakeExecStore) Complete(_ context.Context, _ airuntime.ToolExecutionKey, status, _, _ string) error {
	f.completed = append(f.completed, status)
	return f.completeErr
}

// mutRegistry is a downstream registry with one mutating tool.
type mutRegistry struct {
	result   chatagent.ToolResult
	execErr  error
	executed int
}

func (m *mutRegistry) Specs(chatagent.Request) []chatagent.ToolSpec {
	return []chatagent.ToolSpec{{Name: "mutate_thing", Mutating: true}, {Name: "read_thing"}}
}

func (m *mutRegistry) Execute(_ context.Context, _ chatagent.Request, call chatagent.ToolCall) (chatagent.ToolResult, error) {
	m.executed++
	res := m.result
	res.ToolCallID = call.ID
	return res, m.execErr
}

func mutCall() chatagent.ToolCall {
	return chatagent.ToolCall{ID: "call_1", Name: "mutate_thing", Arguments: `{"x":1}`}
}

// The critical anti-duplication guarantee: when the domain mutation committed
// but recording completion fails, the model must still see success — an error
// here would invite a retry under a fresh tool_call_id and duplicate the
// mutation past the idempotency key.
func TestAuditedRegistryCompleteFailureAfterSuccessStillReturnsResult(t *testing.T) {
	store := &fakeExecStore{claimClaimed: true, completeErr: errors.New("db blip")}
	next := &mutRegistry{result: chatagent.ToolResult{Content: "BERHASIL: 5 slot tersimpan"}}
	reg := auditedToolRegistry{next: next, store: store}

	res, err := reg.Execute(context.Background(), chatagent.Request{SessionID: "s1"}, mutCall())
	if err != nil {
		t.Fatalf("complete failure after successful mutation must not surface an error, got %v", err)
	}
	if !strings.Contains(res.Content, "BERHASIL") {
		t.Fatalf("expected the successful result to pass through, got %q", res.Content)
	}
}

// When the mutation itself failed AND completion recording failed, the model
// must see the failure (both errors joined).
func TestAuditedRegistryCompleteFailureAfterExecFailureReturnsError(t *testing.T) {
	store := &fakeExecStore{claimClaimed: true, completeErr: errors.New("db blip")}
	next := &mutRegistry{execErr: errors.New("insert failed")}
	reg := auditedToolRegistry{next: next, store: store}

	_, err := reg.Execute(context.Background(), chatagent.Request{}, mutCall())
	if err == nil || !strings.Contains(err.Error(), "insert failed") {
		t.Fatalf("expected joined execution error, got %v", err)
	}
}

func TestAuditedRegistryReplaysDurableResult(t *testing.T) {
	store := &fakeExecStore{
		claimClaimed: false,
		claimRecord: airuntime.ToolExecutionRecord{
			ArgumentsHash: airuntime.HashToolArguments(`{"x":1}`),
			Status:        "executed",
			ResultContent: "BERHASIL: sudah tersimpan sebelumnya",
		},
	}
	next := &mutRegistry{}
	reg := auditedToolRegistry{next: next, store: store}

	res, err := reg.Execute(context.Background(), chatagent.Request{}, mutCall())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if next.executed != 0 {
		t.Fatal("replay must not re-execute the mutation")
	}
	if !strings.Contains(res.Content, "sudah tersimpan") {
		t.Fatalf("expected durable result replayed, got %q", res.Content)
	}
}

func TestAuditedRegistryConflictOnDifferentArguments(t *testing.T) {
	store := &fakeExecStore{
		claimClaimed: false,
		claimRecord: airuntime.ToolExecutionRecord{
			ArgumentsHash: airuntime.HashToolArguments(`{"x":"other"}`),
			Status:        "executed",
		},
	}
	reg := auditedToolRegistry{next: &mutRegistry{}, store: store}
	_, err := reg.Execute(context.Background(), chatagent.Request{}, mutCall())
	if !errors.Is(err, airuntime.ErrToolCallConflict) {
		t.Fatalf("expected ErrToolCallConflict, got %v", err)
	}
}

func TestAuditedRegistryPassesThroughNonMutatingTools(t *testing.T) {
	store := &fakeExecStore{claimErr: errors.New("store must not be touched")}
	next := &mutRegistry{result: chatagent.ToolResult{Content: "data"}}
	reg := auditedToolRegistry{next: next, store: store}

	res, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{ID: "c2", Name: "read_thing"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Content != "data" || len(store.completed) != 0 {
		t.Fatalf("read tool must bypass the execution store: %q %v", res.Content, store.completed)
	}
}

func TestAuditedRegistryRejectedOutcomeRecordedAsRejected(t *testing.T) {
	store := &fakeExecStore{claimClaimed: true}
	next := &mutRegistry{result: chatagent.ToolResult{Content: "Slot #1 ditolak validasi", Outcome: "rejected"}}
	reg := auditedToolRegistry{next: next, store: store}

	if _, err := reg.Execute(context.Background(), chatagent.Request{}, mutCall()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(store.completed) != 1 || store.completed[0] != "rejected" {
		t.Fatalf("expected rejected status recorded, got %v", store.completed)
	}
}

// The mutation counter must reflect exactly the calls whose mutation is
// durable: fresh successful executions and replays of already-executed calls —
// never rejections or failures. The stream handler relies on it to report
// partial progress truthfully when a turn dies midway.
func TestAuditedRegistryCountsCommittedMutations(t *testing.T) {
	count := 0

	// Fresh successful execution counts.
	reg := auditedToolRegistry{next: &mutRegistry{result: chatagent.ToolResult{Content: "ok"}}, store: &fakeExecStore{claimClaimed: true}, mutations: &count}
	if _, err := reg.Execute(context.Background(), chatagent.Request{}, mutCall()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 mutation after fresh execution, got %d", count)
	}

	// Replay of an executed call counts (the mutation is durable).
	reg = auditedToolRegistry{next: &mutRegistry{}, store: &fakeExecStore{
		claimRecord: airuntime.ToolExecutionRecord{ArgumentsHash: airuntime.HashToolArguments(`{"x":1}`), Status: "executed"},
	}, mutations: &count}
	if _, err := reg.Execute(context.Background(), chatagent.Request{}, mutCall()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected 2 mutations after executed replay, got %d", count)
	}

	// Rejection and failure must not count.
	reg = auditedToolRegistry{next: &mutRegistry{result: chatagent.ToolResult{Outcome: "rejected"}}, store: &fakeExecStore{claimClaimed: true}, mutations: &count}
	if _, err := reg.Execute(context.Background(), chatagent.Request{}, mutCall()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	reg = auditedToolRegistry{next: &mutRegistry{execErr: errors.New("boom")}, store: &fakeExecStore{claimClaimed: true}, mutations: &count}
	_, _ = reg.Execute(context.Background(), chatagent.Request{}, mutCall())
	if count != 2 {
		t.Fatalf("rejection/failure must not count as mutation, got %d", count)
	}
}

func TestAuditedRegistryRequiresCallID(t *testing.T) {
	reg := auditedToolRegistry{next: &mutRegistry{}, store: &fakeExecStore{claimClaimed: true}}
	_, err := reg.Execute(context.Background(), chatagent.Request{}, chatagent.ToolCall{Name: "mutate_thing"})
	if err == nil {
		t.Fatal("expected error for missing tool call id")
	}
}
