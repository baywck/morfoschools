package collaboration

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var errInvalidResourceSpec = errors.New("invalid collaboration resource spec")

type ResourceSpec struct {
	ParentTable    string
	CollabTable    string
	ParentFKColumn string
}

func (s ResourceSpec) validate() error {
	allowed := map[ResourceSpec]struct{}{
		{ParentTable: "exams", CollabTable: "exam_collaborators", ParentFKColumn: "exam_id"}:                                 {},
		{ParentTable: "courses", CollabTable: "course_collaborators", ParentFKColumn: "course_id"}:                           {},
		{ParentTable: "blueprint_templates", CollabTable: "blueprint_template_collaborators", ParentFKColumn: "template_id"}: {},
	}
	if _, ok := allowed[s]; !ok {
		return errInvalidResourceSpec
	}
	return nil
}

type CollaboratorRow struct {
	ID          string `json:"id"`
	UserID      string `json:"userId"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	Role        string `json:"role"`
	InvitedBy   string `json:"invitedBy"`
	InvitedAt   string `json:"invitedAt"`
}

type OwnerRow struct {
	ID          string `json:"id"`
	UserID      string `json:"userId"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
}

type CollaboratorList struct {
	Owner         *OwnerRow         `json:"owner"`
	Collaborators []CollaboratorRow `json:"collaborators"`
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

func UpdateCollaboratorRole(ctx context.Context, db Execer, spec ResourceSpec, tenantID, collabID, role string) error {
	if err := spec.validate(); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET role = $1 WHERE id = $2 AND tenant_id = $3`, spec.CollabTable), role, collabID, tenantID)
	return err
}

func LoadCollaboratorUserID(ctx context.Context, db Queryer, spec ResourceSpec, tenantID, collabID string) (string, error) {
	if err := spec.validate(); err != nil {
		return "", err
	}
	var userID string
	err := db.QueryRowContext(ctx, fmt.Sprintf(`SELECT user_id::text FROM %s WHERE id = $1 AND tenant_id = $2`, spec.CollabTable), collabID, tenantID).Scan(&userID)
	return userID, err
}

func RemoveCollaborator(ctx context.Context, db Execer, spec ResourceSpec, tenantID, collabID string) (bool, error) {
	if err := spec.validate(); err != nil {
		return false, err
	}
	res, err := db.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE id = $1 AND tenant_id = $2`, spec.CollabTable), collabID, tenantID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func TransferOwnership(ctx context.Context, db interface {
	BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
}, spec ResourceSpec, input TransferOwnershipInput) (oldOwnerID string, changed bool, err error) {
	if err := spec.validate(); err != nil {
		return "", false, err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, fmt.Sprintf(`SELECT owner_user_id::text FROM %s WHERE id = $1 AND tenant_id = $2 FOR UPDATE`, spec.ParentTable), input.ParentID, input.TenantID).Scan(&oldOwnerID); err != nil {
		return "", false, err
	}
	if oldOwnerID == input.NewOwnerID {
		return oldOwnerID, false, nil
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`UPDATE %s SET owner_user_id = $1, updated_at = now() WHERE id = $2 AND tenant_id = $3`, spec.ParentTable), input.NewOwnerID, input.ParentID, input.TenantID); err != nil {
		return "", false, err
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DELETE FROM %s WHERE %s = $1 AND user_id = $2 AND tenant_id = $3`, spec.CollabTable, spec.ParentFKColumn), input.ParentID, input.NewOwnerID, input.TenantID); err != nil {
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

func LoadOwnerID(ctx context.Context, db Queryer, spec ResourceSpec, tenantID, parentID string) (string, error) {
	if err := spec.validate(); err != nil {
		return "", err
	}
	var ownerID string
	err := db.QueryRowContext(ctx, fmt.Sprintf(`SELECT owner_user_id::text FROM %s WHERE id = $1 AND tenant_id = $2`, spec.ParentTable), parentID, tenantID).Scan(&ownerID)
	return ownerID, err
}

func InviteCollaborator(ctx context.Context, db Queryer, spec ResourceSpec, input InviteCollaboratorInput) (string, error) {
	if err := spec.validate(); err != nil {
		return "", err
	}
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
	if err := spec.validate(); err != nil {
		return "", "", err
	}
	q := fmt.Sprintf(`SELECT %s::text, tenant_id::text FROM %s WHERE id = $1`, spec.ParentFKColumn, spec.CollabTable)
	err = db.QueryRowContext(ctx, q, collabID).Scan(&parentID, &tenantID)
	return parentID, tenantID, err
}

func ListCollaborators(ctx context.Context, db Queryer, spec ResourceSpec, tenantID, parentID string) (CollaboratorList, error) {
	var out CollaboratorList
	if err := spec.validate(); err != nil {
		return out, err
	}
	var ownerID, ownerName, ownerEmail sql.NullString
	ownerQuery := fmt.Sprintf(`
		SELECT u.id::text, u.display_name, u.email
		  FROM %s p
		  JOIN users u ON u.id = p.owner_user_id
		 WHERE p.id = $1 AND p.tenant_id = $2`, spec.ParentTable)
	if err := db.QueryRowContext(ctx, ownerQuery, parentID, tenantID).Scan(&ownerID, &ownerName, &ownerEmail); err == nil {
		out.Owner = &OwnerRow{ID: ownerID.String, UserID: ownerID.String, DisplayName: ownerName.String, Email: ownerEmail.String}
	}
	q := fmt.Sprintf(`
		SELECT c.id::text, c.user_id::text, u.display_name, u.email, c.role,
		       COALESCE(c.invited_by::text, ''), c.invited_at::text
		  FROM %s c
		  JOIN users u ON u.id = c.user_id
		 WHERE c.%s = $1 AND c.tenant_id = $2
		 ORDER BY c.invited_at ASC`, spec.CollabTable, spec.ParentFKColumn)
	rows, err := db.QueryContext(ctx, q, parentID, tenantID)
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
