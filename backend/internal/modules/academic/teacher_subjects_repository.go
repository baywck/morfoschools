package academic

import (
	"context"
	"database/sql"
)

type TeacherSubjectRepository struct {
	db *sql.DB
}

func NewTeacherSubjectRepository(db *sql.DB) *TeacherSubjectRepository {
	return &TeacherSubjectRepository{db: db}
}

func (r *TeacherSubjectRepository) ListSubjects(ctx context.Context, tenantID, teacherID string) ([]SubjectRef, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT s.id, s.code, s.name FROM teacher_subjects ts
		 JOIN subjects s ON s.id = ts.subject_id
		 WHERE ts.tenant_id = $1 AND ts.teacher_id = $2 AND ts.status = 'active'
		 ORDER BY s.name`,
		tenantID, teacherID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subjects []SubjectRef
	for rows.Next() {
		var s SubjectRef
		if err := rows.Scan(&s.ID, &s.Code, &s.Name); err != nil {
			continue
		}
		subjects = append(subjects, s)
	}
	if subjects == nil {
		subjects = []SubjectRef{}
	}
	return subjects, nil
}

func (r *TeacherSubjectRepository) TeacherExists(ctx context.Context, tenantID, teacherID string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM teachers WHERE id = $1 AND tenant_id = $2)`, teacherID, tenantID).Scan(&exists)
	return exists, err
}

func (r *TeacherSubjectRepository) SubjectExists(ctx context.Context, tenantID, subjectID string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM subjects WHERE id = $1 AND tenant_id = $2)`, subjectID, tenantID).Scan(&exists)
	return exists, err
}

func (r *TeacherSubjectRepository) Assign(ctx context.Context, tenantID, teacherID, subjectID string) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO teacher_subjects (tenant_id, teacher_id, subject_id, status)
		 VALUES ($1, $2, $3, 'active')
		 ON CONFLICT (tenant_id, teacher_id, subject_id) DO UPDATE SET status = 'active'`,
		tenantID, teacherID, subjectID,
	)
	return err
}

func (r *TeacherSubjectRepository) Unassign(ctx context.Context, tenantID, teacherID, subjectID string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE teacher_subjects SET status = 'archived' WHERE tenant_id = $1 AND teacher_id = $2 AND subject_id = $3`,
		tenantID, teacherID, subjectID,
	)
	return err
}
