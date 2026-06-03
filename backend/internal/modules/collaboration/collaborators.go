package collaboration

import (
	"context"
	"database/sql"
	"fmt"
)

type ResourceSpec struct {
	ParentTable    string
	CollabTable    string
	ParentFKColumn string
}

type CollaboratorRow struct {
	ID          string
	UserID      string
	DisplayName string
	Email       string
	Role        string
	InvitedBy   string
	InvitedAt   string
}

type OwnerRow struct {
	ID          string
	UserID      string
	DisplayName string
	Email       string
}

type CollaboratorList struct {
	Owner         *OwnerRow
	Collaborators []CollaboratorRow
}

type InviteCollaboratorInput struct {
	TenantID  string
	ParentID  string
	UserID    string
	Role      string
	InvitedBy string
}

type TransferOwnershipInput struct {
	TenantID    string
	ParentID    string
	NewOwnerID  string
	ActorUserID string
}

func UpdateCollaboratorRole(ctx context.Context, db Execer, spec ResourceSpec, collabID, role string) error {
	_, err := db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET role = $1 WHERE id = $2`, spec.CollabTable), role, collabID)
	return err
}

func LoadCollaboratorUserID(ctx context.Context, db Queryer, spec ResourceSpec, collabID string) (string, error) {
	var userID string
	err := db.QueryRowContext(ctx, fmt.Sprintf(`SELECT user_id::text FROM %s WHERE id = $1`, spec.CollabTable), collabID).Scan(&userID)
	return userID, err
}

func RemoveCollaborator(ctx context.Context, db Execer, spec ResourceSpec, collabID string) (bool, error) {
	res, err := db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id = $1`, spec.CollabTable), collabID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func TransferOwnership(ctx context.Context, db interface {
	BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
}, spec ResourceSpec, input TransferOwnershipInput) (oldOwnerID string, changed bool, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT owner_user_id::text FROM %s WHERE id = $1 FOR UPDATE`, spec.ParentTable), input.ParentID).Scan(&oldOwnerID); err != nil {
		return "", false, err
	}
	if oldOwnerID == input.NewOwnerID {
		return oldOwnerID, false, nil
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET owner_user_id = $1, updated_at = now() WHERE id = $2`, spec.ParentTable), input.NewOwnerID, input.ParentID); err != nil {
		return "", false, err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s = $1 AND user_id = $2`, spec.CollabTable, spec.ParentFKColumn), input.ParentID, input.NewOwnerID); err != nil {
		return "", false, err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`
		INSERT INTO %s (tenant_id, %s, user_id, role, invited_by)
		VALUES ($1, $2, $3, 'editor', $4)
		ON CONFLICT (%s, user_id) DO UPDATE SET role = 'editor'`, spec.CollabTable, spec.ParentFKColumn, spec.ParentFKColumn), input.TenantID, input.ParentID, oldOwnerID, input.ActorUserID); err != nil {
		return "", false, err
	}
	if err := tx.Commit(); err != nil {
		return "", false, err
	}
	return oldOwnerID, true, nil
}

func IsUserActiveTenantMember(ctx context.Context, db Queryer, tenantID, userID string) (bool, error) {
	var inTenant bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM tenant_memberships WHERE tenant_id = $1 AND user_id = $2 AND status = 'active')`, tenantID, userID).Scan(&inTenant)
	return inTenant, err
}

func LoadOwnerID(ctx context.Context, db Queryer, spec ResourceSpec, parentID string) (string, error) {
	var ownerID string
	err := db.QueryRowContext(ctx, fmt.Sprintf(`SELECT owner_user_id::text FROM %s WHERE id = $1`, spec.ParentTable), parentID).Scan(&ownerID)
	return ownerID, err
}

func InviteCollaborator(ctx context.Context, db Queryer, spec ResourceSpec, input InviteCollaboratorInput) (string, error) {
	q := fmt.Sprintf(`
		INSERT INTO %s (tenant_id, %s, user_id, role, invited_by)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (%s, user_id) DO UPDATE SET role = EXCLUDED.role
		RETURNING id::text`, spec.CollabTable, spec.ParentFKColumn, spec.ParentFKColumn)
	var id string
	err := db.QueryRowContext(ctx, q, input.TenantID, input.ParentID, input.UserID, input.Role, input.InvitedBy).Scan(&id)
	return id, err
}

func ResolveCollaboratorParent(ctx context.Context, db Queryer, spec ResourceSpec, collabID string) (parentID string, tenantID string, err error) {
	q := fmt.Sprintf(`SELECT %s::text, tenant_id::text FROM %s WHERE id = $1`, spec.ParentFKColumn, spec.CollabTable)
	err = db.QueryRowContext(ctx, q, collabID).Scan(&parentID, &tenantID)
	return parentID, tenantID, err
}

func ListCollaborators(ctx context.Context, db Queryer, spec ResourceSpec, parentID string) (CollaboratorList, error) {
	var out CollaboratorList
	var ownerID, ownerName, ownerEmail sql.NullString
	ownerQuery := fmt.Sprintf(`
		SELECT u.id::text, u.display_name, u.email
		  FROM %s p
		  JOIN users u ON u.id = p.owner_user_id
		 WHERE p.id = $1`, spec.ParentTable)
	if err := db.QueryRowContext(ctx, ownerQuery, parentID).Scan(&ownerID, &ownerName, &ownerEmail); err == nil {
		out.Owner = &OwnerRow{ID: ownerID.String, UserID: ownerID.String, DisplayName: ownerName.String, Email: ownerEmail.String}
	}
	q := fmt.Sprintf(`
		SELECT c.id::text, c.user_id::text, u.display_name, u.email, c.role,
		       COALESCE(c.invited_by::text, ''), c.invited_at::text
		  FROM %s c
		  JOIN users u ON u.id = c.user_id
		 WHERE c.%s = $1
		 ORDER BY c.invited_at ASC`, spec.CollabTable, spec.ParentFKColumn)
	rows, err := db.QueryContext(ctx, q, parentID)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	out.Collaborators = make([]CollaboratorRow, 0)
	for rows.Next() {
		var c CollaboratorRow
		if err := rows.Scan(&c.ID, &c.UserID, &c.DisplayName, &c.Email, &c.Role, &c.InvitedBy, &c.InvitedAt); err != nil {
			return out, err
		}
		out.Collaborators = append(out.Collaborators, c)
	}
	return out, rows.Err()
}
