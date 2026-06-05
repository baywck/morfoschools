package collaboration

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
)

type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type AuthContext struct {
	UserID string
	Roles  []string
}

func ResolveExamAccess(ctx context.Context, db Queryer, tenantID string, auth AuthContext, examID string) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || examID == "" || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
	}
	var ownerID string
	var subjectID sql.NullString
	err := db.QueryRowContext(ctx, `SELECT owner_user_id::text, subject_id::text FROM exams WHERE id = $1 AND tenant_id = $2`, examID, tenantID).Scan(&ownerID, &subjectID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return collabdomain.ResourceAccess{}, nil
		}
		return collabdomain.ResourceAccess{}, err
	}
	if collabdomain.IsTenantAdmin(auth.Roles) {
		return collabdomain.RoleAccess(collabdomain.RoleAdmin), nil
	}
	if ownerID == auth.UserID {
		return collabdomain.RoleAccess(collabdomain.RoleOwner), nil
	}
	var role string
	err = db.QueryRowContext(ctx, `SELECT role FROM exam_collaborators WHERE exam_id = $1 AND user_id = $2 AND tenant_id = $3`, examID, auth.UserID, tenantID).Scan(&role)
	switch {
	case err == nil:
		return collabdomain.RoleAccess(collabdomain.Role(role)), nil
	case !errors.Is(err, sql.ErrNoRows):
		return collabdomain.ResourceAccess{}, err
	}
	if subjectID.Valid && subjectID.String != "" {
		var fallback bool
		_ = db.QueryRowContext(ctx, `
			SELECT EXISTS(
			    SELECT 1 FROM teacher_subjects ts
			      JOIN teachers t ON t.id = ts.teacher_id
			     WHERE t.user_id = $1 AND ts.tenant_id = $2 AND ts.subject_id = $3
			       AND ts.status = 'active' AND t.status = 'active'
			)`, auth.UserID, tenantID, subjectID.String).Scan(&fallback)
		if fallback {
			return collabdomain.RoleAccess(collabdomain.RoleSubjectFallback), nil
		}
	}
	return collabdomain.RoleAccess(collabdomain.RoleNone), nil
}

func ResolveCourseAccess(ctx context.Context, db Queryer, tenantID string, auth AuthContext, courseID string) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || courseID == "" || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
	}
	var ownerID string
	err := db.QueryRowContext(ctx, `SELECT owner_user_id::text FROM courses WHERE id = $1 AND tenant_id = $2`, courseID, tenantID).Scan(&ownerID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return collabdomain.ResourceAccess{}, nil
		}
		return collabdomain.ResourceAccess{}, err
	}
	if collabdomain.IsTenantAdmin(auth.Roles) {
		return collabdomain.RoleAccess(collabdomain.RoleAdmin), nil
	}
	if ownerID == auth.UserID {
		return collabdomain.RoleAccess(collabdomain.RoleOwner), nil
	}
	var role string
	err = db.QueryRowContext(ctx, `SELECT role FROM course_collaborators WHERE course_id = $1 AND user_id = $2 AND tenant_id = $3`, courseID, auth.UserID, tenantID).Scan(&role)
	if err == nil {
		return collabdomain.RoleAccess(collabdomain.Role(role)), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return collabdomain.ResourceAccess{}, err
	}
	return collabdomain.RoleAccess(collabdomain.RoleNone), nil
}

func ResolveBlueprintTemplateAccess(ctx context.Context, db Queryer, tenantID string, auth AuthContext, templateID string) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || templateID == "" || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
	}
	var ownerID string
	err := db.QueryRowContext(ctx, `SELECT owner_user_id::text FROM blueprint_templates WHERE id = $1 AND tenant_id = $2`, templateID, tenantID).Scan(&ownerID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return collabdomain.ResourceAccess{}, nil
		}
		return collabdomain.ResourceAccess{}, err
	}
	if collabdomain.IsTenantAdmin(auth.Roles) {
		return collabdomain.RoleAccess(collabdomain.RoleAdmin), nil
	}
	if ownerID == auth.UserID {
		return collabdomain.RoleAccess(collabdomain.RoleOwner), nil
	}
	var role string
	err = db.QueryRowContext(ctx, `SELECT role FROM blueprint_template_collaborators WHERE template_id = $1 AND user_id = $2 AND tenant_id = $3`, templateID, auth.UserID, tenantID).Scan(&role)
	if err == nil {
		return collabdomain.RoleAccess(collabdomain.Role(role)), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return collabdomain.ResourceAccess{}, err
	}
	return collabdomain.RoleAccess(collabdomain.RoleNone), nil
}

func ExamAccessBatch(ctx context.Context, db Queryer, tenantID string, auth AuthContext, examIDs []string) (map[string]collabdomain.ResourceAccess, error) {
	out := make(map[string]collabdomain.ResourceAccess, len(examIDs))
	if len(examIDs) == 0 || auth.UserID == "" {
		return out, nil
	}
	if collabdomain.IsTenantAdmin(auth.Roles) {
		admin := collabdomain.RoleAccess(collabdomain.RoleAdmin)
		for _, id := range examIDs {
			out[id] = admin
		}
		return out, nil
	}
	rows, err := db.QueryContext(ctx, `
		WITH ids AS (SELECT unnest($3::uuid[]) AS exam_id)
		SELECT i.exam_id::text,
		       CASE
		         WHEN e.owner_user_id = $1 THEN 'owner'
		         WHEN c.role IS NOT NULL THEN c.role
		         WHEN e.subject_id IS NOT NULL AND EXISTS (
		           SELECT 1 FROM teacher_subjects ts
		             JOIN teachers t ON t.id = ts.teacher_id
		            WHERE t.user_id = $1 AND ts.tenant_id = $2
		              AND ts.subject_id = e.subject_id
		              AND ts.status = 'active' AND t.status = 'active'
		         ) THEN 'subject_fallback'
		         ELSE ''
		       END AS role
		  FROM ids i
		  JOIN exams e ON e.id = i.exam_id AND e.tenant_id = $2
		  LEFT JOIN exam_collaborators c ON c.exam_id = e.id AND c.user_id = $1 AND c.tenant_id = $2`, auth.UserID, tenantID, pgUUIDArray(examIDs))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, role string
		if err := rows.Scan(&id, &role); err == nil && role != "" {
			out[id] = collabdomain.RoleAccess(collabdomain.Role(role))
		}
	}
	return out, rows.Err()
}

func pgUUIDArray(ids []string) string {
	if len(ids) == 0 {
		return "{}"
	}
	return "{" + strings.Join(ids, ",") + "}"
}
