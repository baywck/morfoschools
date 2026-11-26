package chat

import (
	"context"
	"errors"
	"testing"

	"morfoschools/backend/internal/platform/airuntime"
)

func TestMaintainContextCompressionFailureDoesNotSave(t *testing.T) {
	store := &fakeCompressionStore{
		count: 30,
		rows: []airuntime.MessageRow{
			{ID: "m1", Role: "user", Content: "namaku Bayu", AppendSeq: 1},
		},
	}
	agent := NewWithBudgets(errorLLM{}, Budgets{CompressionMinUncompressedMessages: 1, CompressionTimeoutSeconds: 1, RecentRawTargetTokens: 1, CompressedMaxTokens: 100})
	maintenance := agent.MaintainContext(context.Background(), store, MaintenanceRequest{SessionID: "s1", UserID: "u1", AssistantMessageID: "m1"})
	if !maintenance.CompressionAttempted {
		t.Fatalf("expected compression attempt")
	}
	if maintenance.CompressionStatus != "failed" {
		t.Fatalf("expected failed status, got %q", maintenance.CompressionStatus)
	}
	if store.saved {
		t.Fatalf("compression failure must not save/move marker")
	}
	if store.lastError == "" {
		t.Fatalf("compression failure should be recorded")
	}
}

func TestMaintainContextSuccessfulCompressionSavesLastCompressedMessage(t *testing.T) {
	store := &fakeCompressionStore{
		count: 30,
		rows: []airuntime.MessageRow{
			{ID: "m1", Role: "user", Content: "first long message", AppendSeq: 1},
			{ID: "m2", Role: "assistant", Content: "second long message", AppendSeq: 2},
		},
	}
	agent := NewWithBudgets(successLLM{content: "DURABLE_MEMORY:\n- User said first long message."}, Budgets{CompressionMinUncompressedMessages: 1, CompressionTimeoutSeconds: 1, RecentRawTargetTokens: 1, CompressedMaxTokens: 100})
	maintenance := agent.MaintainContext(context.Background(), store, MaintenanceRequest{SessionID: "s1", UserID: "u1", AssistantMessageID: "m2"})
	if maintenance.CompressionStatus != "success" {
		t.Fatalf("expected success status, got %q", maintenance.CompressionStatus)
	}
	if !store.saved {
		t.Fatalf("expected compressed context to be saved")
	}
	if store.savedThroughID == "" {
		t.Fatalf("expected marker id to be saved")
	}
}

type errorLLM struct{}

func (errorLLM) Complete(context.Context, []Message, float64, int) (LLMResponse, error) {
	return LLMResponse{}, errors.New("provider secret-ish raw error should not be stored")
}

type successLLM struct{ content string }

func (l successLLM) Complete(context.Context, []Message, float64, int) (LLMResponse, error) {
	return LLMResponse{Content: l.content}, nil
}

type fakeCompressionStore struct {
	count          int
	rows           []airuntime.MessageRow
	saved          bool
	savedContent   string
	savedThroughID string
	lastError      string
}

func (s *fakeCompressionStore) CountUncompressed(context.Context, string, string, string) (int, error) {
	return s.count, nil
}

func (s *fakeCompressionStore) LoadMessages(context.Context, string, string, string, int) ([]airuntime.MessageRow, error) {
	return s.rows, nil
}

func (s *fakeCompressionStore) Save(_ context.Context, _ string, _ string, content, throughMessageID string) (bool, error) {
	s.saved = true
	s.savedContent = content
	s.savedThroughID = throughMessageID
	return true, nil
}

func (s *fakeCompressionStore) RecordError(_ context.Context, _ string, _ string, message string) error {
	s.lastError = message
	return nil
}
