package blueprints

import (
	"context"
	"database/sql"
)

type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type Transactioner interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

type DBTX interface {
	Queryer
	Querier
	Execer
}

type WorkflowDB interface {
	DBTX
	Transactioner
}

type DB interface {
	Queryer
	Querier
}
