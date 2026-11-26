package airuntime

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
)

type recordingExecStore struct {
	query string
	args  []any
}

func (s *recordingExecStore) ExecContext(_ context.Context, query string, args ...any) (sql.Result, error) {
	s.query = query
	s.args = args
	return fixedResult(1), nil
}

type fixedResult int64

func (r fixedResult) LastInsertId() (int64, error) { return 0, errors.New("not supported") }
func (r fixedResult) RowsAffected() (int64, error) { return int64(r), nil }

func TestSaveCompressedContextUsesAppendSeqGuard(t *testing.T) {
	store := &recordingExecStore{}
	saved, err := SaveCompressedContext(context.Background(), store, "session-1", "user-1", "LLM output", "00000000-0000-0000-0000-000000000050")
	if err != nil {
		t.Fatalf("SaveCompressedContext returned error: %v", err)
	}
	if !saved {
		t.Fatalf("SaveCompressedContext saved=false")
	}
	if !strings.Contains(store.query, "target.append_seq >=") {
		t.Fatalf("save query must guard monotonic marker by append_seq, query:\n%s", store.query)
	}
	if strings.Contains(store.query, "created_at") {
		t.Fatalf("save query must not use timestamp ordering for marker monotonicity, query:\n%s", store.query)
	}
	if len(store.args) != 4 || store.args[0] != "LLM output" {
		t.Fatalf("unexpected args: %#v", store.args)
	}
}

func TestCountUncompressedMessagesUsesAppendSeq(t *testing.T) {
	store := &recordingQueryStore{}
	_, err := CountUncompressedMessagesForUser(context.Background(), store, "session-1", "user-1", "00000000-0000-0000-0000-000000000050")
	if err != nil {
		t.Fatalf("CountUncompressedMessagesForUser returned error: %v", err)
	}
	if !strings.Contains(store.query, "m.append_seq > marker.append_seq") {
		t.Fatalf("count query must use append_seq marker ordering, query:\n%s", store.query)
	}
	if strings.Contains(store.query, "m.created_at") {
		t.Fatalf("count query must not use timestamp ordering, query:\n%s", store.query)
	}
}

type recordingQueryStore struct {
	query string
	args  []any
}

func (s *recordingQueryStore) QueryRowContext(_ context.Context, query string, args ...any) Row {
	s.query = query
	s.args = args
	return intRow{value: 5}
}

func (s *recordingQueryStore) QueryContext(_ context.Context, query string, args ...any) (Rows, error) {
	s.query = query
	s.args = args
	return emptyRows{}, nil
}

type intRow struct {
	value int
}

func (r intRow) Scan(dest ...any) error {
	if len(dest) > 0 {
		if target, ok := dest[0].(*int); ok {
			*target = r.value
		}
	}
	return nil
}

type emptyRows struct{}

func (emptyRows) Next() bool             { return false }
func (emptyRows) Scan(dest ...any) error { return nil }
func (emptyRows) Close() error           { return nil }
func (emptyRows) Err() error             { return nil }
