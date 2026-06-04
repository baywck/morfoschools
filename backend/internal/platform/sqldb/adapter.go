package sqldb

import (
	"context"
	"database/sql"
)

type Adapter struct {
	DB *sql.DB
}

func New(db *sql.DB) Adapter {
	return Adapter{DB: db}
}

func (a Adapter) QueryRowContext(ctx context.Context, query string, args ...any) Row {
	return a.DB.QueryRowContext(ctx, query, args...)
}

func (a Adapter) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	return a.DB.QueryContext(ctx, query, args...)
}

func (a Adapter) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return a.DB.ExecContext(ctx, query, args...)
}

type Row interface {
	Scan(dest ...any) error
}

type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Close() error
}
