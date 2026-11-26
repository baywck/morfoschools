package exams

import (
	"context"
	"database/sql"
	"strings"

	programsmodule "morfoschools/backend/internal/modules/programs"
)

// gradedQuestion is one question plus its key, read at submit time. Grading
// reads the live tables rather than a snapshot: there is exactly one submit
// per student, so the join is cheap, and a teacher who corrected a wrong key
// mid-exam should have that correction apply.
type gradedQuestion struct {
	ID              string
	Type            string
	Points          float64
	ScoringMode     string
	WrongPenaltyPct *float64
	CorrectAnswer   *string
	CorrectOptions  map[string]bool
	OptionCount     int
}

// normalizeText is the comparison used for short answers: trimmed, folded,
// and with runs of whitespace collapsed. Deliberately not fuzzy — a teacher
// who wants tolerance should use multiple choice or grade it as an essay.
func normalizeText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

func loadGradingKey(ctx context.Context, db Queryer, tenantID, examID string) (map[string]*gradedQuestion, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT q.id::text, q.question_type, q.points, q.scoring_mode, q.wrong_penalty_pct,
		       q.correct_answer,
		       COALESCE((SELECT string_agg(o.id::text, ',') FROM exam_question_options o
		                  WHERE o.question_id = q.id AND o.is_correct), ''),
		       COALESCE((SELECT COUNT(*) FROM exam_question_options o WHERE o.question_id = q.id), 0)
		  FROM exam_questions q
		 WHERE q.exam_id = $1 AND q.tenant_id = $2`, examID, tenantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	key := map[string]*gradedQuestion{}
	for rows.Next() {
		var g gradedQuestion
		var correctIDs string
		if err := rows.Scan(&g.ID, &g.Type, &g.Points, &g.ScoringMode, &g.WrongPenaltyPct,
			&g.CorrectAnswer, &correctIDs, &g.OptionCount); err != nil {
			return nil, err
		}
		g.CorrectOptions = map[string]bool{}
		for _, id := range splitIDs(correctIDs) {
			g.CorrectOptions[id] = true
		}
		key[g.ID] = &g
	}
	return key, rows.Err()
}

// gradeResponse scores one answer. The bool reports whether the question is
// auto-gradable at all; essays are not, and must wait for a teacher.
func gradeResponse(q *gradedQuestion, r SavedResponse) (score float64, autoGraded bool) {
	switch q.Type {
	case "essay":
		return 0, false

	case "short_answer":
		if q.CorrectAnswer == nil || strings.TrimSpace(*q.CorrectAnswer) == "" {
			// No key to compare against — treat as teacher-graded rather than
			// silently marking every student wrong.
			return 0, false
		}
		if r.Answer != nil && normalizeText(*r.Answer) == normalizeText(*q.CorrectAnswer) {
			return q.Points, true
		}
		return 0, true

	case "true_false", "multiple_choice":
		// true_false is stored as two options like any other choice question
		// when options exist; fall back to correct_answer text when it is not.
		if len(q.CorrectOptions) == 0 {
			if q.CorrectAnswer != nil && r.Answer != nil &&
				normalizeText(*r.Answer) == normalizeText(*q.CorrectAnswer) {
				return q.Points, true
			}
			return 0, true
		}
		return gradeChoice(q, r.SelectedIDs), true
	}
	return 0, false
}

// gradeChoice applies the three scoring modes to a choice question.
func gradeChoice(q *gradedQuestion, selected []string) float64 {
	if len(selected) == 0 {
		return 0
	}
	correct, wrong := 0, 0
	seen := map[string]bool{}
	for _, id := range selected {
		if seen[id] {
			continue // a duplicated id must not count twice
		}
		seen[id] = true
		if q.CorrectOptions[id] {
			correct++
		} else {
			wrong++
		}
	}

	switch q.ScoringMode {
	case "correct_one":
		// Any correct pick earns the points — but not alongside a wrong one,
		// otherwise selecting every option would always score full marks.
		if correct > 0 && wrong == 0 {
			return q.Points
		}
		return 0

	case "percentage":
		share := float64(correct) / float64(len(q.CorrectOptions))
		if q.WrongPenaltyPct != nil && wrong > 0 {
			share -= float64(wrong) * (*q.WrongPenaltyPct / 100)
		}
		if share <= 0 {
			return 0
		}
		if share > 1 {
			share = 1
		}
		return q.Points * share

	default: // correct_all
		if wrong == 0 && correct == len(q.CorrectOptions) {
			return q.Points
		}
		return 0
	}
}

// AttemptResult is what submit reports back.
type AttemptResult struct {
	Status        string   `json:"status"`
	Score         *float64 `json:"score"`
	Passed        *bool    `json:"passed"`
	MaxScore      float64  `json:"maxScore"`
	PassingScore  float64  `json:"passingScore"`
	PendingManual int      `json:"pendingManualCount"`
}

// gradeAndFinalize scores every stored response, writes per-response scores,
// and closes the attempt. When any question needs a human the attempt stops at
// 'submitted' and is NOT projected into the program — an ungraded exam has no
// outcome yet, and claiming one would corrupt program progress.
func gradeAndFinalize(ctx context.Context, tx *sql.Tx, tenantID, studentID string, attempt AttemptRow, autoSubmitted bool) (AttemptResult, error) {
	key, err := loadGradingKey(ctx, tx, tenantID, attempt.ExamID)
	if err != nil {
		return AttemptResult{}, err
	}
	responses, err := loadResponses(ctx, tx, attempt.ID)
	if err != nil {
		return AttemptResult{}, err
	}
	byQuestion := map[string]SavedResponse{}
	for _, r := range responses {
		byQuestion[r.QuestionID] = r
	}

	rawScore, pending := 0.0, 0
	totalPoints := 0.0
	for id, q := range key {
		totalPoints += q.Points
		score, auto := gradeResponse(q, byQuestion[id])
		if !auto {
			pending++
			continue
		}
		rawScore += score
		// Only questions the student actually reached get a response row; a
		// blank answer scores zero without needing one.
		if _, answered := byQuestion[id]; answered {
			if _, err := tx.ExecContext(ctx, `
				UPDATE exam_responses SET score = $1, auto_graded = true, updated_at = now()
				 WHERE attempt_id = $2 AND question_id = $3`, score, attempt.ID, id); err != nil {
				return AttemptResult{}, err
			}
		}
	}

	res := AttemptResult{
		MaxScore:      attempt.MaxScore,
		PassingScore:  attempt.PassingScore,
		PendingManual: pending,
	}
	if pending > 0 {
		res.Status = "submitted"
		if _, err := tx.ExecContext(ctx, `
			UPDATE exam_attempts
			   SET status = 'submitted', submitted_at = now(), auto_submitted = $2, frozen_at = NULL
			 WHERE id = $1`, attempt.ID, autoSubmitted); err != nil {
			return AttemptResult{}, err
		}
		return res, nil
	}

	// Raw points are rescaled onto the exam's max_score so the reported grade
	// is comparable across exams with different question counts.
	final := rawScore
	if totalPoints > 0 {
		final = rawScore / totalPoints * attempt.MaxScore
	}
	passed := final >= attempt.PassingScore
	res.Status, res.Score, res.Passed = "graded", &final, &passed

	if _, err := tx.ExecContext(ctx, `
		UPDATE exam_attempts
		   SET status = 'graded', submitted_at = now(), graded_at = now(),
		       score = $2, passed = $3, auto_submitted = $4, frozen_at = NULL
		 WHERE id = $1`, attempt.ID, final, passed, autoSubmitted); err != nil {
		return AttemptResult{}, err
	}
	if err := projectAttemptOutcome(ctx, tx, tenantID, studentID, attempt.ExamID, attempt.ID, passed); err != nil {
		return AttemptResult{}, err
	}
	return res, nil
}

// finalizeAttemptScores closes an attempt from the per-response scores that
// are already stored — the path a teacher takes after grading essays. It uses
// the same rescaling as the automatic path so a manually finished attempt and
// an auto-finished one are directly comparable.
func finalizeAttemptScores(ctx context.Context, tx *sql.Tx, tenantID, studentID string, attempt AttemptRow, graderUserID string) (AttemptResult, error) {
	var earned, totalPoints float64
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE((SELECT SUM(COALESCE(r.score, 0)) FROM exam_responses r WHERE r.attempt_id = $1), 0),
		       COALESCE((SELECT SUM(q.points) FROM exam_questions q WHERE q.exam_id = $2 AND q.tenant_id = $3), 0)`,
		attempt.ID, attempt.ExamID, tenantID).Scan(&earned, &totalPoints); err != nil {
		return AttemptResult{}, err
	}
	final := earned
	if totalPoints > 0 {
		final = earned / totalPoints * attempt.MaxScore
	}
	passed := final >= attempt.PassingScore

	if _, err := tx.ExecContext(ctx, `
		UPDATE exam_attempts
		   SET status = 'graded', score = $2, passed = $3,
		       graded_at = now(), graded_by = NULLIF($4,'')::uuid,
		       submitted_at = COALESCE(submitted_at, now())
		 WHERE id = $1`, attempt.ID, final, passed, graderUserID); err != nil {
		return AttemptResult{}, err
	}
	if err := projectAttemptOutcome(ctx, tx, tenantID, studentID, attempt.ExamID, attempt.ID, passed); err != nil {
		return AttemptResult{}, err
	}
	return AttemptResult{
		Status: "graded", Score: &final, Passed: &passed,
		MaxScore: attempt.MaxScore, PassingScore: attempt.PassingScore,
	}, nil
}

// projectAttemptOutcome mirrors projectCourseCompletion in the courses module:
// the Exam owns the outcome, the Program only records it against its item.
// A failed attempt is still terminal evidence — it is recorded as completed
// with result 'failed' so the program shows an honest state rather than an
// eternally pending step.
func projectAttemptOutcome(ctx context.Context, tx *sql.Tx, tenantID, studentID, examID, attemptID string, passed bool) error {
	result := "failed"
	if passed {
		result = "passed"
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO program_item_progress (
			tenant_id, enrollment_id, program_item_id, student_id, section_id,
			status, result, completed_at, exam_attempt_id
		)
		SELECT e.tenant_id, e.id, pi.id, e.student_id, pi.section_id,
		       'completed', $5, now(), $4
		  FROM program_enrollments e
		  JOIN programs p ON p.id = e.program_id AND p.status = 'published'
		  JOIN program_items pi ON pi.program_id = e.program_id
		 WHERE e.tenant_id = $1 AND e.student_id = $2 AND e.status IN ('active', 'completed')
		   AND pi.item_type = 'exam' AND pi.item_id = $3
		ON CONFLICT (tenant_id, enrollment_id, program_item_id) DO UPDATE
		SET status = 'completed', result = EXCLUDED.result,
		    completed_at = EXCLUDED.completed_at, exam_attempt_id = EXCLUDED.exam_attempt_id`,
		tenantID, studentID, examID, attemptID, result); err != nil {
		return err
	}
	return programsmodule.RecomputeStudentOutcomes(ctx, tx, tenantID, studentID)
}
