package identity

import (
	"context"
	"database/sql"
	"strings"
)

const actorContextListLimitSQL = "50"

type ActorContextInput struct {
	UserID            string
	Email             string
	DisplayName       string
	IsPlatformAdmin   bool
	EffectiveTenantID *string
	Roles             []string
}

type ActorContext struct {
	UserID            string               `json:"userId"`
	Email             string               `json:"email,omitempty"`
	DisplayName       string               `json:"displayName"`
	IsPlatformAdmin   bool                 `json:"isPlatformAdmin"`
	EffectiveTenantID *string              `json:"effectiveTenantId,omitempty"`
	Tenant            *ActorTenantContext  `json:"tenant,omitempty"`
	Roles             []string             `json:"roles"`
	Teacher           *ActorTeacherContext `json:"teacher,omitempty"`
}

type ActorTenantContext struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

type ActorTeacherContext struct {
	ID                  string                           `json:"id"`
	EmployeeID          string                           `json:"employeeId,omitempty"`
	Specialization      string                           `json:"specialization,omitempty"`
	Subjects            []ActorSubjectContext            `json:"subjects"`
	TeachingAssignments []ActorTeachingAssignmentContext `json:"teachingAssignments"`
}

type ActorSubjectContext struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type ActorTeachingAssignmentContext struct {
	SubjectID        string  `json:"subjectId"`
	SubjectCode      string  `json:"subjectCode"`
	SubjectName      string  `json:"subjectName"`
	ClassSectionID   string  `json:"classSectionId"`
	ClassSectionName string  `json:"classSectionName"`
	GradeLevel       string  `json:"gradeLevel"`
	AcademicYearID   string  `json:"academicYearId"`
	AcademicYearName string  `json:"academicYearName"`
	SemesterID       *string `json:"semesterId,omitempty"`
	SemesterName     *string `json:"semesterName,omitempty"`
}

func LoadAuthenticatedActorContext(ctx context.Context, db Queryer, input ActorContextInput) (ActorContext, error) {
	actor := ActorContext{
		UserID:          input.UserID,
		Email:           input.Email,
		DisplayName:     input.DisplayName,
		IsPlatformAdmin: input.IsPlatformAdmin,
		Roles:           append([]string(nil), input.Roles...),
	}

	tenantID := ""
	if input.EffectiveTenantID != nil {
		tenantID = strings.TrimSpace(*input.EffectiveTenantID)
	}
	if tenantID == "" {
		return actor, nil
	}
	actor.EffectiveTenantID = stringPtr(tenantID)

	tenant, err := loadActorTenantContext(ctx, db, tenantID)
	if err != nil && err != sql.ErrNoRows {
		return actor, err
	}
	if err == nil {
		actor.Tenant = &tenant
	}

	teacher, err := loadActorTeacherContext(ctx, db, tenantID, input.UserID)
	if err == sql.ErrNoRows {
		return actor, nil
	}
	if err != nil {
		return actor, err
	}

	teacher.Subjects, err = loadActorTeacherSubjects(ctx, db, tenantID, teacher.ID)
	if err != nil {
		return actor, err
	}
	teacher.TeachingAssignments, err = loadActorTeachingAssignments(ctx, db, tenantID, teacher.ID)
	if err != nil {
		return actor, err
	}
	actor.Teacher = &teacher
	return actor, nil
}

func loadActorTenantContext(ctx context.Context, db Queryer, tenantID string) (ActorTenantContext, error) {
	var tenant ActorTenantContext
	err := db.QueryRowContext(ctx, `SELECT id::text, name, code FROM tenants WHERE id = $1`, tenantID).Scan(&tenant.ID, &tenant.Name, &tenant.Code)
	return tenant, err
}

func loadActorTeacherContext(ctx context.Context, db Queryer, tenantID, userID string) (ActorTeacherContext, error) {
	var teacher ActorTeacherContext
	err := db.QueryRowContext(ctx, `
		SELECT id::text, COALESCE(employee_id, ''), COALESCE(specialization, '')
		  FROM teachers
		 WHERE tenant_id = $1
		   AND user_id = $2
		   AND status = 'active'
		 LIMIT 1`, tenantID, userID).Scan(&teacher.ID, &teacher.EmployeeID, &teacher.Specialization)
	if teacher.Subjects == nil {
		teacher.Subjects = []ActorSubjectContext{}
	}
	if teacher.TeachingAssignments == nil {
		teacher.TeachingAssignments = []ActorTeachingAssignmentContext{}
	}
	return teacher, err
}

func loadActorTeacherSubjects(ctx context.Context, db Queryer, tenantID, teacherID string) ([]ActorSubjectContext, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT s.id::text, s.code, s.name
		  FROM teacher_subjects ts
		  JOIN subjects s ON s.id = ts.subject_id AND s.tenant_id = ts.tenant_id
		 WHERE ts.tenant_id = $1
		   AND ts.teacher_id = $2
		   AND ts.status = 'active'
		   AND s.status = 'active'
		 ORDER BY s.name
		 LIMIT `+actorContextListLimitSQL, tenantID, teacherID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	subjects := []ActorSubjectContext{}
	for rows.Next() {
		var subject ActorSubjectContext
		if err := rows.Scan(&subject.ID, &subject.Code, &subject.Name); err != nil {
			return subjects, err
		}
		subjects = append(subjects, subject)
	}
	return subjects, rows.Err()
}

func loadActorTeachingAssignments(ctx context.Context, db Queryer, tenantID, teacherID string) ([]ActorTeachingAssignmentContext, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT s.id::text,
		       s.code,
		       s.name,
		       cs.id::text,
		       cs.name,
		       cs.grade_level,
		       ay.id::text,
		       ay.name,
		       sem.id::text,
		       sem.name
		  FROM teaching_assignments ta
		  JOIN subjects s ON s.id = ta.subject_id AND s.tenant_id = ta.tenant_id
		  JOIN class_sections cs ON cs.id = ta.class_section_id AND cs.tenant_id = ta.tenant_id
		  JOIN academic_years ay ON ay.id = ta.academic_year_id AND ay.tenant_id = ta.tenant_id
		  LEFT JOIN semesters sem ON sem.id = ta.semester_id AND sem.tenant_id = ta.tenant_id
		 WHERE ta.tenant_id = $1
		   AND ta.teacher_id = $2
		   AND ta.status = 'active'
		 ORDER BY ay.name DESC, cs.grade_level, cs.name, s.name
		 LIMIT `+actorContextListLimitSQL, tenantID, teacherID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	assignments := []ActorTeachingAssignmentContext{}
	for rows.Next() {
		var assignment ActorTeachingAssignmentContext
		var semesterID sql.NullString
		var semesterName sql.NullString
		if err := rows.Scan(
			&assignment.SubjectID,
			&assignment.SubjectCode,
			&assignment.SubjectName,
			&assignment.ClassSectionID,
			&assignment.ClassSectionName,
			&assignment.GradeLevel,
			&assignment.AcademicYearID,
			&assignment.AcademicYearName,
			&semesterID,
			&semesterName,
		); err != nil {
			return assignments, err
		}
		if semesterID.Valid {
			assignment.SemesterID = stringPtr(semesterID.String)
		}
		if semesterName.Valid {
			assignment.SemesterName = stringPtr(semesterName.String)
		}
		assignments = append(assignments, assignment)
	}
	return assignments, rows.Err()
}

func stringPtr(value string) *string {
	return &value
}
