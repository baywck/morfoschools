package agentruntime

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
)

type runtimeResult int64

func (r runtimeResult) LastInsertId() (int64, error) { return 0, nil }
func (r runtimeResult) RowsAffected() (int64, error) { return int64(r), nil }

type runtimeRow struct{ scan func(dest ...any) error }

func (r runtimeRow) Scan(dest ...any) error { return r.scan(dest...) }

type runtimeRows struct {
	items []MessageRow
	idx   int
}

func (r *runtimeRows) Next() bool {
	if r.idx >= len(r.items) {
		return false
	}
	r.idx++
	return true
}
func (r *runtimeRows) Scan(dest ...any) error {
	item := r.items[r.idx-1]
	if len(dest) > 0 {
		if p, ok := dest[0].(*string); ok {
			*p = item.Role
		}
	}
	if len(dest) > 1 {
		if p, ok := dest[1].(*string); ok {
			*p = item.Content
		}
	}
	if len(dest) > 2 {
		if p, ok := dest[2].(*string); ok {
			*p = item.CreatedAt
		}
	}
	return nil
}
func (r *runtimeRows) Close() error { return nil }

type scopedRuntimeStore struct {
	sessionID string
	tenantID  string
	userID    string
	scopeKey  string
	memory    []byte
	messages  []MessageRow
	touched   bool
}

func (s *scopedRuntimeStore) QueryRowContext(ctx context.Context, query string, args ...any) Row {
	_ = ctx
	q := strings.Join(strings.Fields(query), " ")
	switch {
	case strings.Contains(q, "SELECT m.memory_json"):
		if args[0] == s.sessionID && args[1] == s.tenantID && args[2] == s.scopeKey {
			return runtimeRow{scan: func(dest ...any) error {
				*dest[0].(*[]byte) = append([]byte(nil), s.memory...)
				return nil
			}}
		}
		return runtimeRow{scan: func(dest ...any) error { return sql.ErrNoRows }}
	case strings.Contains(q, "SELECT id FROM ai_sessions"):
		if args[0] == s.sessionID && args[1] == s.userID && args[2] == s.scopeKey && args[3] == s.tenantID {
			return runtimeRow{scan: func(dest ...any) error {
				*dest[0].(*string) = s.sessionID
				return nil
			}}
		}
		return runtimeRow{scan: func(dest ...any) error { return sql.ErrNoRows }}
	case strings.Contains(q, "INSERT INTO ai_sessions"):
		return runtimeRow{scan: func(dest ...any) error {
			*dest[0].(*string) = "new-session"
			return nil
		}}
	case strings.Contains(q, "SELECT user_id::text FROM ai_sessions"):
		if args[0] == s.sessionID {
			return runtimeRow{scan: func(dest ...any) error {
				*dest[0].(*string) = s.userID
				return nil
			}}
		}
	}
	return runtimeRow{scan: func(dest ...any) error { return errors.New("unexpected query: " + q) }}
}

func (s *scopedRuntimeStore) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	_ = ctx
	if !strings.Contains(query, "JOIN ai_sessions") {
		return nil, errors.New("expected user-scoped ai_sessions join")
	}
	if args[0] != s.sessionID || args[1] != s.userID {
		return &runtimeRows{}, nil
	}
	return &runtimeRows{items: s.messages}, nil
}

func (s *scopedRuntimeStore) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	_ = ctx
	q := strings.Join(strings.Fields(query), " ")
	switch {
	case strings.Contains(q, "INSERT INTO agent_session_memory"):
		if args[0] == s.sessionID && args[1] == s.tenantID && args[2] == s.scopeKey {
			if len(args) > 3 {
				s.memory = []byte(args[3].(string))
			}
			return runtimeResult(1), nil
		}
		return runtimeResult(0), nil
	case strings.Contains(q, "UPDATE ai_sessions SET message_count"):
		if args[0] == s.sessionID && args[1] == s.userID {
			s.touched = true
			return runtimeResult(1), nil
		}
		return runtimeResult(0), nil
	}
	return runtimeResult(0), errors.New("unexpected exec: " + q)
}

func TestSessionMemoryRequiresMatchingTenantAndScope(t *testing.T) {
	ctx := context.Background()
	store := &scopedRuntimeStore{sessionID: "session-1", tenantID: "tenant-1", userID: "user-1", scopeKey: "exam:1", memory: []byte(`{"ok":true}`)}

	got, err := LoadSessionMemoryJSON(ctx, store, "tenant-1", "session-1", "exam:1")
	if err != nil || string(got) != `{"ok":true}` {
		t.Fatalf("expected scoped memory, got %q err=%v", string(got), err)
	}
	got, err = LoadSessionMemoryJSON(ctx, store, "tenant-2", "session-1", "exam:1")
	if err != nil {
		t.Fatalf("unexpected mismatch load error: %v", err)
	}
	if got != nil {
		t.Fatalf("expected no memory for tenant mismatch, got %q", string(got))
	}

	if err := SaveSessionMemoryJSON(ctx, store, "tenant-2", "session-1", "exam:1", []byte(`{"pwn":true}`)); err != nil {
		t.Fatalf("unexpected mismatch save error: %v", err)
	}
	if string(store.memory) != `{"ok":true}` {
		t.Fatalf("tenant mismatch save changed memory to %q", string(store.memory))
	}
}

func TestSessionHelpersAreUserScoped(t *testing.T) {
	ctx := context.Background()
	store := &scopedRuntimeStore{
		sessionID: "session-1",
		tenantID:  "tenant-1",
		userID:    "user-1",
		scopeKey:  "exam:1",
		messages:  []MessageRow{{Role: "user", Content: "owned", CreatedAt: "now"}},
	}

	messages, err := LoadSessionMessagesForUser(ctx, store, "session-1", "user-2")
	if err != nil {
		t.Fatalf("unexpected foreign user message load error: %v", err)
	}
	if len(messages) != 0 {
		t.Fatalf("expected no messages for foreign user, got %#v", messages)
	}

	messages, err = LoadSessionMessagesForUser(ctx, store, "session-1", "user-1")
	if err != nil || len(messages) != 1 || messages[0].Content != "owned" {
		t.Fatalf("expected owned message, got %#v err=%v", messages, err)
	}

	if err := TouchSessionForUser(ctx, store, "session-1", "user-2"); err != nil {
		t.Fatalf("unexpected foreign touch error: %v", err)
	}
	if store.touched {
		t.Fatal("foreign user touched session")
	}
	if err := TouchSessionForUser(ctx, store, "session-1", "user-1"); err != nil {
		t.Fatalf("unexpected owner touch error: %v", err)
	}
	if !store.touched {
		t.Fatal("owner did not touch session")
	}
}

func TestResolveOrCreateSessionRequiresTenantUserAndScopeForSuppliedSession(t *testing.T) {
	ctx := context.Background()
	store := &scopedRuntimeStore{sessionID: "session-1", tenantID: "tenant-1", userID: "user-1", scopeKey: "exam:1"}

	id, err := ResolveOrCreateSession(ctx, store, "session-1", "tenant-2", "user-1", "exam:1")
	if err != nil {
		t.Fatalf("unexpected resolve error: %v", err)
	}
	if id == "session-1" {
		t.Fatal("reused supplied session across tenant mismatch")
	}

	id, err = ResolveOrCreateSession(ctx, store, "session-1", "tenant-1", "user-1", "exam:1")
	if err != nil || id != "session-1" {
		t.Fatalf("expected supplied session reuse, got %q err=%v", id, err)
	}
}
