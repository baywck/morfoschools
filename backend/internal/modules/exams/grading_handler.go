package exams

import (
	"net/http"
	"strings"
)

// GradedAnswer is one question of a submitted attempt as the teacher sees it,
// with the student's answer and whatever score it already carries.
type GradedAnswer struct {
	QuestionID   string   `json:"questionId"`
	QuestionType string   `json:"questionType"`
	Content      string   `json:"content"`
	Points       float64  `json:"points"`
	SortOrder    int      `json:"sortOrder"`
	Answer       *string  `json:"answer"`
	SelectedIDs  []string `json:"selectedOptionIds"`
	Score        *float64 `json:"score"`
	Feedback     *string  `json:"feedback"`
	AutoGraded   bool     `json:"autoGraded"`
	Rubric       *string  `json:"rubric"`
}

// HandleGetAttemptForGrading returns a submitted attempt with every answer,
// so the teacher can grade essays without a request per question.
func (h *Handler) HandleGetAttemptForGrading(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	attemptID := r.PathValue("attemptId")

	var examID, studentName string
	if err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT a.exam_id::text, COALESCE(u.display_name, u.email)
		  FROM exam_attempts a
		  JOIN students st ON st.id = a.student_id
		  JOIN users u ON u.id = st.user_id
		 WHERE a.id = $1 AND a.tenant_id = $2`, attemptID, tenantID,
	).Scan(&examID, &studentName); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Sesi ujian tidak ditemukan", r)
		return
	}
	if !h.canOverseeExam(r, tenantID, examID) {
		h.deps.WriteError(w, http.StatusForbidden, "forbidden", "Kamu tidak berhak menilai ujian ini", r)
		return
	}

	rows, err := h.deps.DB.QueryContext(r.Context(), `
		SELECT q.id::text, q.question_type, q.content, q.points, q.sort_order,
		       r.answer, COALESCE(array_to_string(r.selected_option_ids, ','), ''),
		       r.score, r.feedback, COALESCE(r.auto_graded, false), q.rubric::text
		  FROM exam_questions q
		  LEFT JOIN exam_responses r ON r.question_id = q.id AND r.attempt_id = $1
		 WHERE q.exam_id = $2 AND q.tenant_id = $3
		 ORDER BY q.sort_order, q.id`, attemptID, examID, tenantID)
	if err != nil {
		h.deps.Logger.Error("load attempt answers failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "grading_failed", "Tidak bisa memuat jawaban", r)
		return
	}
	defer rows.Close()
	answers := []GradedAnswer{}
	for rows.Next() {
		var a GradedAnswer
		var joined string
		var autoGraded bool
		if err := rows.Scan(&a.QuestionID, &a.QuestionType, &a.Content, &a.Points, &a.SortOrder,
			&a.Answer, &joined, &a.Score, &a.Feedback, &autoGraded, &a.Rubric); err != nil {
			h.deps.Logger.Error("scan graded answer failed", "error", err)
			continue
		}
		a.AutoGraded = autoGraded
		a.SelectedIDs = splitIDs(joined)
		answers = append(answers, a)
	}

	attempt, err := scanAttempt(h.deps.DB.QueryRowContext(r.Context(),
		`SELECT `+attemptColumns+` FROM exam_attempts a WHERE a.id = $1 AND a.tenant_id = $2`,
		attemptID, tenantID))
	if err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Sesi ujian tidak ditemukan", r)
		return
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{
		"attempt":     attempt,
		"studentName": studentName,
		"answers":     answers,
	})
}

// HandleSaveGrades stores manual scores. Grades can be saved repeatedly while
// the teacher works; only `finalize: true` closes the attempt and lets the
// result reach the student's program progress.
func (h *Handler) HandleSaveGrades(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:grade") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	attemptID := r.PathValue("attemptId")

	var examID, studentID string
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT exam_id::text, student_id::text FROM exam_attempts WHERE id = $1 AND tenant_id = $2`,
		attemptID, tenantID).Scan(&examID, &studentID); err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Sesi ujian tidak ditemukan", r)
		return
	}
	if !h.canOverseeExam(r, tenantID, examID) {
		h.deps.WriteError(w, http.StatusForbidden, "forbidden", "Kamu tidak berhak menilai ujian ini", r)
		return
	}

	var req struct {
		Grades []struct {
			QuestionID string   `json:"questionId"`
			Score      *float64 `json:"score"`
			Feedback   string   `json:"feedback"`
		} `json:"grades"`
		Finalize bool `json:"finalize"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "grading_failed", "Tidak bisa menyimpan nilai", r)
		return
	}
	defer tx.Rollback()

	for _, g := range req.Grades {
		if !isUUID(g.QuestionID) || g.Score == nil {
			continue
		}
		// A score above the question's own points would silently inflate the
		// rescaled total, so it is clamped rather than trusted.
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO exam_responses (tenant_id, attempt_id, question_id, score, feedback, auto_graded)
			SELECT $1, $2, q.id, LEAST(GREATEST($4, 0), q.points), NULLIF($5,''), false
			  FROM exam_questions q
			 WHERE q.id = $3 AND q.exam_id = $6
			ON CONFLICT (attempt_id, question_id) DO UPDATE
			SET score = EXCLUDED.score, feedback = EXCLUDED.feedback,
			    auto_graded = false, updated_at = now()`,
			tenantID, attemptID, g.QuestionID, *g.Score, strings.TrimSpace(g.Feedback), examID,
		); err != nil {
			h.deps.Logger.Error("save grade failed", "error", err)
			h.deps.WriteError(w, http.StatusInternalServerError, "grading_failed", "Tidak bisa menyimpan nilai", r)
			return
		}
	}

	auth := h.deps.AuthFromContext(r)
	resp := map[string]any{"status": "saved"}
	if req.Finalize {
		attempt, err := scanAttempt(tx.QueryRowContext(r.Context(),
			`SELECT `+attemptColumns+` FROM exam_attempts a WHERE a.id = $1 AND a.tenant_id = $2`,
			attemptID, tenantID))
		if err != nil {
			h.deps.WriteError(w, http.StatusNotFound, "not_found", "Sesi ujian tidak ditemukan", r)
			return
		}
		if attempt.Status == "in_progress" {
			h.deps.WriteError(w, http.StatusConflict, "not_submitted", "Siswa belum mengumpulkan ujian ini", r)
			return
		}
		var ungraded int
		if err := tx.QueryRowContext(r.Context(), `
			SELECT COUNT(*) FROM exam_questions q
			 WHERE q.exam_id = $1 AND q.tenant_id = $2 AND q.question_type = 'essay'
			   AND EXISTS (SELECT 1 FROM exam_responses r
			                WHERE r.attempt_id = $3 AND r.question_id = q.id
			                  AND (r.answer IS NOT NULL AND r.answer <> ''))
			   AND NOT EXISTS (SELECT 1 FROM exam_responses r
			                    WHERE r.attempt_id = $3 AND r.question_id = q.id AND r.score IS NOT NULL)`,
			examID, tenantID, attemptID).Scan(&ungraded); err != nil {
			h.deps.WriteError(w, http.StatusInternalServerError, "grading_failed", "Tidak bisa memeriksa kelengkapan nilai", r)
			return
		}
		if ungraded > 0 {
			h.deps.WriteValidation(w, map[string]string{
				"grades": "Masih ada jawaban esai yang belum dinilai",
			}, r)
			return
		}
		result, err := finalizeAttemptScores(r.Context(), tx, tenantID, studentID, attempt, auth.UserID)
		if err != nil {
			h.deps.Logger.Error("finalize attempt failed", "error", err)
			h.deps.WriteError(w, http.StatusInternalServerError, "grading_failed", "Tidak bisa menuntaskan penilaian", r)
			return
		}
		resp = map[string]any{"status": "finalized", "result": result}
	}

	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "grading_failed", "Tidak bisa menyimpan nilai", r)
		return
	}
	h.deps.Audit(r, &tenantID, auth.UserID, "exams.attempt.grade", "exam_attempt", attemptID)
	h.deps.WriteJSON(w, http.StatusOK, resp)
}
