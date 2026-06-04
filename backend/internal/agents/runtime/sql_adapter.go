package agentruntime

import (
	"context"
	"database/sql"
)

type SQLStore struct {
	DB *sql.DB
}

func NewSQLStore(db *sql.DB) SQLStore {
	return SQLStore{DB: db}
}

func (s SQLStore) QueryRowContext(ctx context.Context, query string, args ...any) Row {
	return s.DB.QueryRowContext(ctx, query, args...)
}

func (s SQLStore) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	return s.DB.QueryContext(ctx, query, args...)
}

func (s SQLStore) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return s.DB.ExecContext(ctx, query, args...)
}
