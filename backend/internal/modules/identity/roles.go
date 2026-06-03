package identity

import (
	"context"
	"database/sql"
)

type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type RoleRow struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func ListRoles(ctx context.Context, db Queryer, tenantID string) ([]RoleRow, error) {
	rows, err := db.QueryContext(ctx, `SELECT id, slug, name FROM roles WHERE tenant_id = $1 ORDER BY name`, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	roles := make([]RoleRow, 0)
	for rows.Next() {
		var role RoleRow
		if err := rows.Scan(&role.ID, &role.Slug, &role.Name); err != nil {
			continue
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}
