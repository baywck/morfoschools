package exams

import (
	"context"
	"database/sql"
)

// CanProctor is the ONE definition of proctor duty — used by both the
// monitoring list and the unlock action so they can never disagree.
//
// Exam write access is deliberately NOT the rule here: the teacher watching
// a room is often not the subject teacher, and conversely being able to
// author questions should not by itself grant the power to release a frozen
// student. Duty is its own assignment (exam_proctors).
//
// Passing an empty classSectionID asks "may this user proctor this exam at
// all" — true when they hold any duty row for it. That is what gates the
// monitoring page; the per-row check then narrows to the student's class.
func CanProctor(ctx context.Context, db Queryer, tenantID, userID, examID, classSectionID string) bool {
	if tenantID == "" || userID == "" || examID == "" {
		return false
	}
	var allowed bool
	err := db.QueryRowContext(ctx, `
		SELECT
			-- The exam owner always retains oversight of their own exam.
			EXISTS(SELECT 1 FROM exams e
			        WHERE e.id = $2 AND e.tenant_id = $1 AND e.owner_user_id = $3)
			OR EXISTS(
				SELECT 1 FROM exam_proctors p
				JOIN teachers t ON t.id = p.teacher_id
				WHERE p.exam_id = $2 AND p.tenant_id = $1
				  AND t.user_id = $3 AND t.status = 'active'
				  -- A NULL class_section_id is duty over every class.
				  AND (p.class_section_id IS NULL
				       OR $4 = '' OR p.class_section_id::text = $4))`,
		tenantID, examID, userID, classSectionID,
	).Scan(&allowed)
	if err != nil && err != sql.ErrNoRows {
		return false
	}
	return allowed
}

// ProctorRow is one duty assignment as shown in the teacher UI.
type ProctorRow struct {
	ID             string  `json:"id"`
	TeacherID      string  `json:"teacherId"`
	TeacherName    string  `json:"teacherName"`
	ClassSectionID *string `json:"classSectionId"`
	ClassName      *string `json:"className"`
	CreatedAt      string  `json:"createdAt"`
}

func listProctors(ctx context.Context, db Queryer, tenantID, examID string) ([]ProctorRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT p.id, p.teacher_id, COALESCE(u.display_name, u.email),
		       p.class_section_id::text, cs.name, p.created_at::text
		  FROM exam_proctors p
		  JOIN teachers t ON t.id = p.teacher_id
		  JOIN users u ON u.id = t.user_id
		  LEFT JOIN class_sections cs ON cs.id = p.class_section_id
		 WHERE p.tenant_id = $1 AND p.exam_id = $2
		 ORDER BY cs.name NULLS FIRST, u.display_name`,
		tenantID, examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProctorRow{}
	for rows.Next() {
		var p ProctorRow
		if err := rows.Scan(&p.ID, &p.TeacherID, &p.TeacherName, &p.ClassSectionID, &p.ClassName, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// examClassRow is a class that can reach this exam through an enrolled
// program — the only classes worth assigning a proctor to.
type examClassRow struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	GradeLevel string `json:"gradeLevel"`
}

// listExamClasses finds the class sections whose students can reach this exam.
// It walks the same path the student gate walks (program item -> enrolled
// program -> student -> class), so the proctor UI never offers a class that
// will never show up in monitoring.
func listExamClasses(ctx context.Context, db Queryer, tenantID, examID string) ([]examClassRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT DISTINCT cs.id, cs.name, cs.grade_level
		  FROM class_sections cs
		  JOIN students s ON s.class_section_id = cs.id AND s.status = 'active'
		  JOIN program_enrollments e ON e.student_id = s.id AND e.status IN ('active','completed')
		  JOIN program_items pi ON pi.program_id = e.program_id
		 WHERE cs.tenant_id = $1 AND pi.tenant_id = $1
		   AND pi.item_type = 'exam' AND pi.item_id = $2
		 ORDER BY cs.name`,
		tenantID, examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []examClassRow{}
	for rows.Next() {
		var c examClassRow
		if err := rows.Scan(&c.ID, &c.Name, &c.GradeLevel); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
