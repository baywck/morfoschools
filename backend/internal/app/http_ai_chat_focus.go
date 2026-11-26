package app

import (
	"context"
	"strconv"
	"strings"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
)

// enrichMagicFocus makes the opaque page context usable by the model:
//  1. When an exam is active, it embeds the exam's human metadata (title,
//     subject, grade, status) so the agent never asks the teacher for facts
//     the page already shows ("mapel apa? kelas berapa?").
//  2. It translates entity UUIDs (questionId / slotId / groupId) into the
//     teacher-facing ordinal numbers the question tools address
//     ("fokusSoalNomor", "fokusGrupNomor") — the model never handles UUIDs.
//
// Mutates the map in place; a failed lookup simply leaves the hints absent.
func (a *App) enrichMagicFocus(ctx context.Context, tenantID string, active map[string]string) {
	if active == nil {
		return
	}
	examID := ""
	for _, k := range []string{"examId", "examID", "exam_id"} {
		if v := strings.TrimSpace(active[k]); v != "" {
			examID = v
			break
		}
	}
	if examID == "" {
		a.enrichCourseFocus(ctx, tenantID, active)
		a.enrichProgramFocus(ctx, tenantID, active)
		return
	}
	var title, subject, grade, status string
	var usesKisi bool
	if err := a.db.QueryRowContext(ctx, `
		SELECT e.title, COALESCE(s.name, ''), COALESCE(e.grade_level, ''), e.status, e.uses_kisi_kisi
		  FROM exams e
		  LEFT JOIN subjects s ON s.id = e.subject_id
		 WHERE e.id = $1 AND e.tenant_id = NULLIF($2, '')::uuid`,
		examID, tenantID,
	).Scan(&title, &subject, &grade, &status, &usesKisi); err == nil {
		active["examTitle"] = title
		if subject != "" {
			active["examSubject"] = subject
		}
		if grade != "" {
			active["examGradeLevel"] = grade
		}
		active["examStatus"] = status
		if usesKisi {
			active["examUsesKisiKisi"] = "true"
		}
	}
	targetID := strings.TrimSpace(active["questionId"])
	if targetID == "" {
		targetID = strings.TrimSpace(active["slotId"]) // slot id == question row id (ADR-0017)
	}
	groupID := strings.TrimSpace(active["groupId"])
	if targetID == "" && groupID == "" {
		return
	}
	rows, err := a.db.QueryContext(ctx, `
		SELECT q.id::text, COALESCE(q.group_id::text, '')
		  FROM exam_questions q
		 WHERE q.exam_id = $1
		 ORDER BY `+blueprintsmodule.ItemOrderBy, examID)
	if err != nil {
		return
	}
	defer rows.Close()
	nomor := 0
	var groupNomor []string
	for rows.Next() {
		var id, gid string
		if err := rows.Scan(&id, &gid); err != nil {
			return
		}
		nomor++
		if id == targetID {
			active["fokusSoalNomor"] = strconv.Itoa(nomor)
		}
		if groupID != "" && gid == groupID {
			groupNomor = append(groupNomor, strconv.Itoa(nomor))
		}
	}
	if len(groupNomor) > 0 {
		active["fokusGrupNomor"] = strings.Join(groupNomor, ",")
	}
}

// enrichCourseFocus embeds human metadata for the active course page so the
// course-builder agent never asks for facts the page already shows.
func (a *App) enrichCourseFocus(ctx context.Context, tenantID string, active map[string]string) {
	courseID := strings.TrimSpace(active["courseId"])
	if courseID == "" {
		return
	}
	var title, status, subject string
	var moduleCount, lessonCount int
	if err := a.db.QueryRowContext(ctx, `
		SELECT c.title, c.status, COALESCE(s.name, ''),
		       (SELECT count(*) FROM course_modules m WHERE m.course_id = c.id),
		       (SELECT count(*) FROM course_lessons l JOIN course_modules m ON m.id = l.module_id WHERE m.course_id = c.id)
		  FROM courses c
		  LEFT JOIN subjects s ON s.id = c.subject_id
		 WHERE c.id = $1 AND c.tenant_id = NULLIF($2, '')::uuid`,
		courseID, tenantID,
	).Scan(&title, &status, &subject, &moduleCount, &lessonCount); err != nil {
		return
	}
	active["courseTitle"] = title
	active["courseStatus"] = status
	if subject != "" {
		active["courseSubject"] = subject
	}
	active["courseModuleCount"] = strconv.Itoa(moduleCount)
	active["courseLessonCount"] = strconv.Itoa(lessonCount)
}

// enrichProgramFocus embeds human metadata for the active program page.
func (a *App) enrichProgramFocus(ctx context.Context, tenantID string, active map[string]string) {
	programID := strings.TrimSpace(active["programId"])
	if programID == "" {
		return
	}
	var title, status, kind, grade string
	var sectionCount, itemCount int
	if err := a.db.QueryRowContext(ctx, `
		SELECT p.title, p.status, p.kind, COALESCE(p.grade_level, ''),
		       (SELECT count(*) FROM program_sections s WHERE s.program_id = p.id),
		       (SELECT count(*) FROM program_items i WHERE i.program_id = p.id)
		  FROM programs p
		 WHERE p.id = $1 AND p.tenant_id = NULLIF($2, '')::uuid`,
		programID, tenantID,
	).Scan(&title, &status, &kind, &grade, &sectionCount, &itemCount); err != nil {
		return
	}
	active["programTitle"] = title
	active["programStatus"] = status
	active["programKind"] = kind
	if grade != "" {
		active["programGradeLevel"] = grade
	}
	active["programSectionCount"] = strconv.Itoa(sectionCount)
	active["programItemCount"] = strconv.Itoa(itemCount)
}
