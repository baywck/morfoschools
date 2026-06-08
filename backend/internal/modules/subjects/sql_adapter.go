package subjects

import (
	"context"
	"database/sql"
)

type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Close() error
}

type SQLQueryer struct {
	DB *sql.DB
}

func NewSQLQueryer(db *sql.DB) SQLQueryer {
	return SQLQueryer{DB: db}
}

func (q SQLQueryer) QueryContext(ctx context.Context, query string, args ...any) (Rows, error) {
	return q.DB.QueryContext(ctx, query, args...)
}
