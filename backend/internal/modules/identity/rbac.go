package identity

import "context"

func HasPermission(permissions []string, permission string) bool {
	for _, p := range permissions {
		if p == permission {
			return true
		}
	}
	return false
}

func HasAnyRole(roles []string, allowed ...string) bool {
	for _, have := range roles {
		for _, want := range allowed {
			if have == want {
				return true
			}
		}
	}
	return false
}

func LoadRolesAndPermissions(ctx context.Context, db Queryer, userID string, tenantID *string) ([]string, []string, error) {
	var roles []string
	var perms []string

	query := `SELECT DISTINCT r.slug FROM user_roles ur JOIN roles r ON r.id = ur.role_id WHERE ur.user_id = $1`
	args := []any{userID}
	if tenantID != nil {
		query += ` AND (ur.tenant_id = $2 OR r.tenant_id IS NULL)`
		args = append(args, *tenantID)
	}

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var slug string
		if err := rows.Scan(&slug); err != nil {
			return nil, nil, err
		}
		roles = append(roles, slug)
	}

	permQuery := `SELECT DISTINCT p.slug
		FROM user_roles ur
		JOIN role_permissions rp ON rp.role_id = ur.role_id
		JOIN permissions p ON p.id = rp.permission_id
		WHERE ur.user_id = $1`
	permArgs := []any{userID}
	if tenantID != nil {
		permQuery += ` AND (ur.tenant_id = $2 OR (SELECT tenant_id FROM roles WHERE id = ur.role_id) IS NULL)`
		permArgs = append(permArgs, *tenantID)
	}

	rows2, err := db.QueryContext(ctx, permQuery, permArgs...)
	if err != nil {
		return roles, nil, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var slug string
		if err := rows2.Scan(&slug); err != nil {
			return roles, nil, err
		}
		perms = append(perms, slug)
	}

	return roles, perms, nil
}
