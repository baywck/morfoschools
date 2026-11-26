package exams

import (
	"context"
	"database/sql"
	"strings"

	programsmodule "morfoschools/backend/internal/modules/programs"
)

// reachableExamCondition is the ONE gate for which exams a student may open.
// It is the structural twin of reachableCourseCondition in the courses module:
// a published exam linked as an item of a published program the student is
// enrolled in, where a `sequential` section only exposes the item once every
// earlier required item in that section is complete.
//
// Exam scheduling rides on this deliberately — program_assignments carry
// starts_at/ends_at, and enrollments are materialized lazily from them, so
// "the exam opens at 08:00" needs no exam-level window of its own.
//
// Expects the exam aliased as `e`, $1 = tenant, $2 = student.
//
// The list query deliberately does NOT use this: it uses examGate.Enrolled +
// examGate.Unlocked separately so a locked exam is shown greyed out with the
// prerequisite named, instead of vanishing. This composition keeps every
// open-the-exam path (loadReachableExam) strict — visible never means startable.
var examGate = programsmodule.StudentGateFor("exam", "e")

var reachableExamCondition = examGate.Reachable

// MyExamRow is one card in the student's exam list.
type MyExamRow struct {
	ID              string  `json:"id"`
	Title           string  `json:"title"`
	Description     *string `json:"description"`
	SubjectName     *string `json:"subjectName"`
	ExamType        string  `json:"examType"`
	DurationMinutes *int    `json:"durationMinutes"`
	QuestionCount   int     `json:"questionCount"`
	MaxAttempts     int     `json:"maxAttempts"`
	AttemptsUsed    int     `json:"attemptsUsed"`
	// State of the most recent attempt, empty when never started.
	AttemptID     *string  `json:"attemptId"`
	AttemptStatus *string  `json:"attemptStatus"`
	Frozen        bool     `json:"frozen"`
	Score         *float64 `json:"score"`
	Passed        *bool    `json:"passed"`
	ShowResult    bool     `json:"showResult"`
	// Sequential gating. Locked exams stay in the list so the student can see
	// what is coming and what unblocks it; BlockedBy names the prerequisite.
	Unlocked  bool    `json:"unlocked"`
	BlockedBy *string `json:"blockedBy"`
}

// listMyExams returns every ENROLLED exam — locked ones included, flagged —
// with the student's latest attempt folded in. The LATERAL join picks that
// attempt per exam in one pass rather than a follow-up query per card.
//
// Locked exams are listed rather than filtered so an empty screen means "your
// program has no exams", not "you have exams but cannot see why they are gone".
//
// ponytail: three correlated subplans per row (enrolled + unlocked + reason).
// Collapse into one `JOIN LATERAL (SELECT bool_or(...), min(...) ... HAVING
// count(*) > 0) gate ON true` if a student page ever shows up in a profile.
func listMyExams(ctx context.Context, db *sql.DB, tenantID, studentID string) ([]MyExamRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT e.id, e.title, e.description, s.name, e.exam_type, e.duration_minutes,
		       COALESCE((SELECT COUNT(*) FROM exam_questions q WHERE q.exam_id = e.id AND q.tenant_id = $1), 0),
		       e.max_attempts, e.show_result_immediately,
		       COALESCE((SELECT COUNT(*) FROM exam_attempts a
		                  WHERE a.exam_id = e.id AND a.student_id = $2 AND a.status <> 'voided'), 0),
		       last.id::text, last.status, (last.frozen_at IS NOT NULL), last.score, last.passed,
		       `+examGate.Unlocked+` AS unlocked,
		       `+examGate.BlockedBy+` AS blocked_by
		  FROM exams e
		  LEFT JOIN subjects s ON s.id = e.subject_id
		  LEFT JOIN LATERAL (
		       SELECT a.id, a.status, a.frozen_at, a.score, a.passed
		         FROM exam_attempts a
		        WHERE a.exam_id = e.id AND a.student_id = $2 AND a.status <> 'voided'
		        ORDER BY a.attempt_no DESC
		        LIMIT 1
		  ) last ON true
		 WHERE e.tenant_id = $1 AND `+examGate.Enrolled+`
		 ORDER BY unlocked DESC, e.title`, tenantID, studentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MyExamRow{}
	for rows.Next() {
		var m MyExamRow
		if err := rows.Scan(
			&m.ID, &m.Title, &m.Description, &m.SubjectName, &m.ExamType, &m.DurationMinutes,
			&m.QuestionCount, &m.MaxAttempts, &m.ShowResult, &m.AttemptsUsed,
			&m.AttemptID, &m.AttemptStatus, &m.Frozen, &m.Score, &m.Passed,
			&m.Unlocked, &m.BlockedBy,
		); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ExamPolicy is the delivery configuration a running attempt is governed by.
type ExamPolicy struct {
	ID                    string  `json:"id"`
	Title                 string  `json:"title"`
	Description           *string `json:"description"`
	SubjectName           *string `json:"subjectName"`
	ExamType              string  `json:"examType"`
	DurationMinutes       *int    `json:"durationMinutes"`
	MaxScore              float64 `json:"maxScore"`
	PassingScore          float64 `json:"passingScore"`
	ShuffleQuestions      bool    `json:"shuffleQuestions"`
	ShuffleOptions        bool    `json:"shuffleOptions"`
	ShowResultImmediately bool    `json:"showResultImmediately"`
	MaxAttempts           int     `json:"maxAttempts"`
	ProctoringEnabled     bool    `json:"proctoringEnabled"`
	RequireFullscreen     bool    `json:"requireFullscreen"`
	BlockTabSwitch        bool    `json:"blockTabSwitch"`
	BlockCopyPaste        bool    `json:"blockCopyPaste"`
	MaxViolations         int     `json:"maxViolations"`
	QuestionCount         int     `json:"questionCount"`
	TotalPoints           float64 `json:"totalPoints"`
}

// loadReachableExam reads the exam policy only if the student may reach it.
// Returns sql.ErrNoRows when the exam is out of reach — callers must not
// distinguish "does not exist" from "not yours" in the response.
func loadReachableExam(ctx context.Context, db Queryer, tenantID, studentID, examID string) (ExamPolicy, error) {
	var p ExamPolicy
	err := db.QueryRowContext(ctx, `
		SELECT e.id, e.title, e.description, s.name, e.exam_type, e.duration_minutes,
		       e.max_score, e.passing_score,
		       e.shuffle_questions, e.shuffle_options, e.show_result_immediately,
		       e.max_attempts, e.proctoring_enabled, e.require_fullscreen,
		       e.block_tab_switch, e.block_copy_paste, e.max_violations,
		       COALESCE((SELECT COUNT(*) FROM exam_questions q WHERE q.exam_id = e.id AND q.tenant_id = $1), 0),
		       COALESCE((SELECT SUM(q.points) FROM exam_questions q WHERE q.exam_id = e.id AND q.tenant_id = $1), 0)
		  FROM exams e
		  LEFT JOIN subjects s ON s.id = e.subject_id
		 WHERE e.id = $3 AND e.tenant_id = $1 AND `+reachableExamCondition,
		tenantID, studentID, examID,
	).Scan(
		&p.ID, &p.Title, &p.Description, &p.SubjectName, &p.ExamType, &p.DurationMinutes,
		&p.MaxScore, &p.PassingScore,
		&p.ShuffleQuestions, &p.ShuffleOptions, &p.ShowResultImmediately,
		&p.MaxAttempts, &p.ProctoringEnabled, &p.RequireFullscreen,
		&p.BlockTabSwitch, &p.BlockCopyPaste, &p.MaxViolations,
		&p.QuestionCount, &p.TotalPoints,
	)
	return p, err
}

// AttemptRow is the attempt state the runner and the lobby both read.
type AttemptRow struct {
	ID             string   `json:"id"`
	ExamID         string   `json:"examId"`
	AttemptNo      int      `json:"attemptNo"`
	Status         string   `json:"status"`
	StartedAt      string   `json:"startedAt"`
	DeadlineAt     *string  `json:"deadlineAt"`
	SubmittedAt    *string  `json:"submittedAt"`
	ViolationCount int      `json:"violationCount"`
	FrozenAt       *string  `json:"frozenAt"`
	Statement      *string  `json:"unlockStatement"`
	AutoSubmitted  bool     `json:"autoSubmitted"`
	Score          *float64 `json:"score"`
	Passed         *bool    `json:"passed"`
	MaxScore       float64  `json:"maxScoreSnapshot"`
	PassingScore   float64  `json:"passingScoreSnapshot"`
}

const attemptColumns = `a.id, a.exam_id, a.attempt_no, a.status, a.started_at::text,
	a.deadline_at::text, a.submitted_at::text, a.violation_count, a.frozen_at::text,
	a.unlock_statement, a.auto_submitted, a.score, a.passed,
	a.max_score_snapshot, a.passing_score_snapshot`

func scanAttempt(row interface{ Scan(...any) error }) (AttemptRow, error) {
	var a AttemptRow
	err := row.Scan(&a.ID, &a.ExamID, &a.AttemptNo, &a.Status, &a.StartedAt,
		&a.DeadlineAt, &a.SubmittedAt, &a.ViolationCount, &a.FrozenAt,
		&a.Statement, &a.AutoSubmitted, &a.Score, &a.Passed,
		&a.MaxScore, &a.PassingScore)
	return a, err
}

// loadStudentAttempt reads one attempt, scoped to its owner so a student can
// never address someone else's attempt by guessing an id.
func loadStudentAttempt(ctx context.Context, db Queryer, tenantID, studentID, attemptID string) (AttemptRow, error) {
	return scanAttempt(db.QueryRowContext(ctx,
		`SELECT `+attemptColumns+` FROM exam_attempts a
		  WHERE a.id = $1 AND a.tenant_id = $2 AND a.student_id = $3`,
		attemptID, tenantID, studentID))
}

func listStudentAttempts(ctx context.Context, db Queryer, tenantID, studentID, examID string) ([]AttemptRow, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT `+attemptColumns+` FROM exam_attempts a
		  WHERE a.tenant_id = $1 AND a.student_id = $2 AND a.exam_id = $3 AND a.status <> 'voided'
		  ORDER BY a.attempt_no`, tenantID, studentID, examID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AttemptRow{}
	for rows.Next() {
		a, err := scanAttempt(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// SavedResponse is one stored answer, echoed back so a resumed attempt
// restores exactly what the student had entered.
type SavedResponse struct {
	QuestionID  string   `json:"questionId"`
	Answer      *string  `json:"answer"`
	SelectedIDs []string `json:"selectedOptionIds"`
	Flagged     bool     `json:"flagged"`
}

// UUID arrays cross the wire as a comma-joined string in both directions
// (array_to_string here, string_to_array on write). That keeps every query
// driver-agnostic — no array Scanner, no pgx-specific types in the module.
func splitIDs(joined string) []string {
	if joined == "" {
		return []string{}
	}
	return strings.Split(joined, ",")
}

func loadResponses(ctx context.Context, db Queryer, attemptID string) ([]SavedResponse, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT question_id::text, answer,
		       COALESCE(array_to_string(selected_option_ids, ','), ''), flagged
		  FROM exam_responses WHERE attempt_id = $1`, attemptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []SavedResponse{}
	for rows.Next() {
		var r SavedResponse
		var joined string
		if err := rows.Scan(&r.QuestionID, &r.Answer, &joined, &r.Flagged); err != nil {
			return nil, err
		}
		r.SelectedIDs = splitIDs(joined)
		out = append(out, r)
	}
	return out, rows.Err()
}
