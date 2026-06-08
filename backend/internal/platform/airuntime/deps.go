package airuntime

import (
	"context"
	"database/sql"
)

type Row interface {
	Scan(dest ...any) error
}

type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) Row
	QueryContext(ctx context.Context, query string, args ...any) (Rows, error)
}

type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type Store interface {
	Queryer
	Execer
}
