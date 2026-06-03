package identity

import (
	"context"
	"database/sql"
	"strconv"
)

type Beginner interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

type UserListFilter struct {
	Search string
	Status string
	Role   string
	Limit  int
	Offset int
}

type UserRow struct {
	ID              string `json:"id"`
	Email           string `json:"email"`
	DisplayName     string `json:"displayName"`
	Status          string `json:"status"`
	IsPlatformAdmin bool   `json:"isPlatformAdmin"`
	CreatedAt       string `json:"createdAt"`
}

type CreateUserInput struct {
	TenantID     string
	Email        string
	DisplayName  string
	PasswordHash string
	RoleSlug     string
}

type UpdateUserInput struct {
	UserID       string
	Email        *string
	DisplayName  *string
	PasswordHash *string
	Status       *string
}

func UpdateUser(ctx context.Context, db Execer, input UpdateUserInput) error {
	if input.Email != nil {
		if _, err := db.ExecContext(ctx, `UPDATE users SET email = $1, updated_at = now() WHERE id = $2`, *input.Email, input.UserID); err != nil {
			return err
		}
	}
	if input.DisplayName != nil {
		if _, err := db.ExecContext(ctx, `UPDATE users SET display_name = $1, updated_at = now() WHERE id = $2`, *input.DisplayName, input.UserID); err != nil {
			return err
		}
	}
	if input.PasswordHash != nil {
		if _, err := db.ExecContext(ctx, `UPDATE password_credentials SET password_hash = $1 WHERE user_id = $2`, *input.PasswordHash, input.UserID); err != nil {
			return err
		}
	}
	if input.Status != nil {
		if _, err := db.ExecContext(ctx, `UPDATE users SET status = $1, updated_at = now() WHERE id = $2`, *input.Status, input.UserID); err != nil {
			return err
		}
	}
	return nil
}

func LoadUser(ctx context.Context, db Queryer, userID string) (UserRow, error) {
	var u UserRow
	err := db.QueryRowContext(ctx, `SELECT id, email, display_name, status, is_platform_admin, created_at FROM users WHERE id = $1`, userID).Scan(&u.ID, &u.Email, &u.DisplayName, &u.Status, &u.IsPlatformAdmin, &u.CreatedAt)
	return u, err
}

func UserExistsByEmail(ctx context.Context, db Queryer, email string) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1)`, email).Scan(&exists)
	return exists, err
}

func UserEmailTakenByOther(ctx context.Context, db Queryer, email, userID string) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email = $1 AND id != $2)`, email, userID).Scan(&exists)
	return exists, err
}

func UserBelongsToTenant(ctx context.Context, db Queryer, tenantID, userID string) (bool, error) {
	var exists bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tenant_memberships WHERE tenant_id = $1 AND user_id = $2)`, tenantID, userID).Scan(&exists)
	return exists, err
}

func ListUsers(ctx context.Context, db Queryer, tenantID string, filter UserListFilter) ([]UserRow, int, error) {
	countQuery := `SELECT COUNT(*) FROM users u JOIN tenant_memberships tm ON tm.user_id = u.id WHERE tm.tenant_id = $1`
	countArgs := []any{tenantID}
	argIdx := 2
	appendFilters := func(query string, args []any, idx int) (string, []any, int) {
		if filter.Role != "" {
			query += ` AND EXISTS(SELECT 1 FROM user_roles ur JOIN roles rl ON rl.id = ur.role_id WHERE ur.tenant_id = $1 AND ur.user_id = u.id AND rl.slug = $` + strconv.Itoa(idx) + `)`
			args = append(args, filter.Role)
			idx++
		}
		if filter.Search != "" {
			query += ` AND (u.display_name ILIKE $` + strconv.Itoa(idx) + ` OR u.email ILIKE $` + strconv.Itoa(idx) + `)`
			args = append(args, "%"+filter.Search+"%")
			idx++
		}
		if filter.Status != "" {
			query += ` AND u.status = $` + strconv.Itoa(idx)
			args = append(args, filter.Status)
			idx++
		}
		return query, args, idx
	}
	countQuery, countArgs, _ = appendFilters(countQuery, countArgs, argIdx)
	var total int
	if err := db.QueryRowContext(ctx, countQuery, countArgs...).Scan(&total); err != nil {
		return nil, 0, err
	}
	query := `SELECT u.id, u.email, u.display_name, u.status, u.is_platform_admin, u.created_at
		FROM users u
		JOIN tenant_memberships tm ON tm.user_id = u.id
		WHERE tm.tenant_id = $1`
	args := []any{tenantID}
	query, args, argIdx = appendFilters(query, args, 2)
	query += ` ORDER BY u.created_at DESC LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, filter.Limit, filter.Offset)
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	users := make([]UserRow, 0)
	for rows.Next() {
		var u UserRow
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &u.Status, &u.IsPlatformAdmin, &u.CreatedAt); err != nil {
			continue
		}
		users = append(users, u)
	}
	return users, total, rows.Err()
}

func ArchiveUserWithProfiles(ctx context.Context, db Beginner, userID string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := ArchiveUser(ctx, tx, userID); err != nil {
		return err
	}
	if err := ArchiveAllProfilesForUser(ctx, tx, userID); err != nil {
		return err
	}
	return tx.Commit()
}

func CreateUser(ctx context.Context, db Beginner, input CreateUserInput) (string, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var userID string
	if err := tx.QueryRowContext(ctx, `INSERT INTO users (email, display_name, status) VALUES ($1, $2, 'active') RETURNING id`, input.Email, input.DisplayName).Scan(&userID); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO password_credentials (user_id, password_hash) VALUES ($1, $2)`, userID, input.PasswordHash); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tenant_memberships (tenant_id, user_id, status, is_primary) VALUES ($1, $2, 'active', true)`, input.TenantID, userID); err != nil {
		return "", err
	}
	if input.RoleSlug != "" {
		_, _ = tx.ExecContext(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id) SELECT $1, $2, id FROM roles WHERE tenant_id = $1 AND slug = $3`, input.TenantID, userID, input.RoleSlug)
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	return userID, nil
}
