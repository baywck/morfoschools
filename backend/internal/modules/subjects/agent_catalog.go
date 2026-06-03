package subjects

import (
	"context"
	"strings"
)

type Rows interface {
	Next() bool
	Scan(dest ...any) error
	Close() error
}

type Queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (Rows, error)
}

func ListSubjectNames(ctx context.Context, db Queryer, tenantID string, limit int) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT name FROM subjects WHERE tenant_id=$1 ORDER BY name LIMIT $2`, tenantID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil {
			names = append(names, name)
		}
	}
	return names, nil
}

func InferSubjectName(ctx context.Context, db Queryer, tenantID, lower string) (string, error) {
	names, err := ListSubjectNamesByLength(ctx, db, tenantID)
	if err != nil {
		return "", err
	}
	for _, name := range names {
		if strings.Contains(lower, strings.ToLower(name)) {
			return name, nil
		}
	}
	return "", nil
}

func ListSubjectNamesByLength(ctx context.Context, db Queryer, tenantID string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `SELECT name FROM subjects WHERE tenant_id=$1 ORDER BY length(name) DESC`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err == nil {
			names = append(names, name)
		}
	}
	return names, nil
}
