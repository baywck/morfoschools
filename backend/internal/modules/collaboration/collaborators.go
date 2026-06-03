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
