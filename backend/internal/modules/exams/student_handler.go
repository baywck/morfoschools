package exams

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	coursesmodule "morfoschools/backend/internal/modules/courses"
)

// countedViolationTypes are the client-reported events that move the
// violation counter. Anything else is recorded for the record but never
// costs the student an attempt — the browser is not trusted to invent
// new categories of misconduct.
var countedViolationTypes = map[string]bool{
	"fullscreen_exit": true,
	"tab_switch":      true,
	"window_blur":     true,
	"copy_paste":      true,
}

// maxEventsPerReport caps one batch so a malfunctioning or hostile client
// cannot turn the events endpoint into an unbounded insert loop.
const maxEventsPerReport = 20

// savedResponseInput is one answer in an autosave batch. The JSON shape is
// passed straight through to Postgres, so the field tags are part of the
// query contract in HandleSaveResponses.
type savedResponseInput struct {
	QuestionID  string   `json:"questionId"`
	Answer      *string  `json:"answer"`
	SelectedIDs []string `json:"selectedOptionIds"`
	Flagged     bool     `json:"flagged"`
}

// isUUID rejects malformed ids before they reach a ::uuid cast, which would
// otherwise abort the whole batch with a type error.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return true
}

// requireStudent resolves the caller's student profile. Mirrors the courses
// module's version; the permission is exams:take, which only the student role
// holds.
func (h *Handler) requireStudent(w http.ResponseWriter, r *http.Request) (tenantID, studentID string) {
	if !h.deps.RequirePermission(w, r, "exams:take") {
		return "", ""
	}
	tenantID = h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return "", ""
	}
	auth := h.deps.AuthFromContext(r)
	studentID, err := coursesmodule.StudentIDForUser(r.Context(), h.deps.DB, tenantID, auth.UserID)
	if err != nil {
		h.deps.Logger.Error("resolve student failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "student_lookup_failed", "Tidak bisa membaca profil siswa", r)
		return "", ""
	}
	if studentID == "" {
		h.deps.WriteError(w, http.StatusForbidden, "not_a_student", "Hanya siswa yang bisa mengakses halaman ini", r)
		return "", ""
	}
	return tenantID, studentID
}

func (h *Handler) HandleMyExams(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	// Access grants are materialized lazily on visit, so a student who lands
	// here first still sees exams opened while they were away.
	if err := coursesmodule.SyncStudentEnrollments(r.Context(), h.deps.DB, tenantID, studentID); err != nil {
		h.deps.Logger.Error("sync enrollments failed", "error", err)
		// Non-fatal: already-materialized enrollments still render.
	}
	exams, err := listMyExams(r.Context(), h.deps.DB, tenantID, studentID)
	if err != nil {
		h.deps.Logger.Error("list my exams failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "exams_lookup_failed", "Tidak bisa memuat daftar ujian", r)
		return
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"exams": exams})
}

// HandleMyExamLobby returns everything the pre-exam screen shows: the policy
// (which becomes the rules card) and the student's attempt history.
func (h *Handler) HandleMyExamLobby(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	if err := coursesmodule.SyncStudentEnrollments(r.Context(), h.deps.DB, tenantID, studentID); err != nil {
		h.deps.Logger.Error("sync enrollments failed", "error", err)
	}
	exam, err := loadReachableExam(r.Context(), h.deps.DB, tenantID, studentID, r.PathValue("id"))
	if err != nil {
		h.notFoundOrError(w, r, err, "Ujian tidak ditemukan atau belum terbuka untukmu")
		return
	}
	attempts, err := listStudentAttempts(r.Context(), h.deps.DB, tenantID, studentID, exam.ID)
	if err != nil {
		h.deps.Logger.Error("list attempts failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "attempts_lookup_failed", "Tidak bisa memuat riwayat pengerjaan", r)
		return
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"exam": exam, "attempts": attempts})
}

// HandleStartAttempt starts or resumes. It is idempotent: an in-progress
// attempt is returned as-is rather than replaced, so a double-click or a
// reconnect can never cost a student their work or an attempt.
func (h *Handler) HandleStartAttempt(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	exam, err := loadReachableExam(r.Context(), h.deps.DB, tenantID, studentID, r.PathValue("id"))
	if err != nil {
		h.notFoundOrError(w, r, err, "Ujian tidak ditemukan atau belum terbuka untukmu")
		return
	}
	if exam.QuestionCount == 0 {
		h.deps.WriteError(w, http.StatusConflict, "empty_exam", "Ujian ini belum punya soal", r)
		return
	}

	// Resume wins over everything: never start a second attempt while one is live.
	existing, err := scanAttempt(h.deps.DB.QueryRowContext(r.Context(),
		`SELECT `+attemptColumns+` FROM exam_attempts a
		  WHERE a.tenant_id = $1 AND a.exam_id = $2 AND a.student_id = $3 AND a.status = 'in_progress'`,
		tenantID, exam.ID, studentID))
	if err == nil {
		h.deps.WriteJSON(w, http.StatusOK, map[string]any{"attempt": existing, "resumed": true})
		return
	}
	if err != sql.ErrNoRows {
		h.deps.Logger.Error("load live attempt failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "attempt_failed", "Tidak bisa memulai ujian", r)
		return
	}

	var used int
	if err := h.deps.DB.QueryRowContext(r.Context(),
		`SELECT COUNT(*) FROM exam_attempts WHERE tenant_id = $1 AND exam_id = $2 AND student_id = $3 AND status <> 'voided'`,
		tenantID, exam.ID, studentID).Scan(&used); err != nil {
		h.deps.Logger.Error("count attempts failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "attempt_failed", "Tidak bisa memulai ujian", r)
		return
	}
	if used >= exam.MaxAttempts {
		h.deps.WriteError(w, http.StatusConflict, "attempts_exhausted", "Kesempatan mengerjakan ujian ini sudah habis", r)
		return
	}

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "attempt_failed", "Tidak bisa memulai ujian", r)
		return
	}
	defer tx.Rollback()

	var attemptID string
	// The unique partial index on status='in_progress' is what actually makes
	// concurrent starts safe; this INSERT simply loses the race cleanly.
	if err := tx.QueryRowContext(r.Context(), `
		INSERT INTO exam_attempts (tenant_id, exam_id, student_id, attempt_no, status,
		                           max_score_snapshot, passing_score_snapshot, last_seen_at)
		VALUES ($1, $2, $3, $4, 'in_progress', $5, $6, now())
		RETURNING id`,
		tenantID, exam.ID, studentID, used+1, exam.MaxScore, exam.PassingScore,
	).Scan(&attemptID); err != nil {
		h.deps.Logger.Error("create attempt failed", "error", err)
		h.deps.WriteError(w, http.StatusConflict, "attempt_failed", "Ujian sudah dimulai di perangkat lain — muat ulang halaman", r)
		return
	}

	rows, err := loadPaperRows(r.Context(), tx, tenantID, exam.ID)
	if err != nil {
		h.deps.Logger.Error("load paper failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "attempt_failed", "Tidak bisa menyiapkan soal", r)
		return
	}
	paper := buildPaper(rows, exam, attemptID)
	paperJSON, err := json.Marshal(paper)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "attempt_failed", "Tidak bisa menyiapkan soal", r)
		return
	}
	// The deadline is fixed here, on the server, and never recomputed from a
	// client clock. An exam without a duration has no deadline at all.
	if _, err := tx.ExecContext(r.Context(), `
		UPDATE exam_attempts
		   SET paper = $2::jsonb,
		       deadline_at = CASE WHEN $3::int IS NULL THEN NULL
		                          ELSE started_at + ($3::int * interval '1 minute') END
		 WHERE id = $1`, attemptID, string(paperJSON), exam.DurationMinutes); err != nil {
		h.deps.Logger.Error("store paper failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "attempt_failed", "Tidak bisa menyiapkan soal", r)
		return
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "attempt_failed", "Tidak bisa memulai ujian", r)
		return
	}

	attempt, err := loadStudentAttempt(r.Context(), h.deps.DB, tenantID, studentID, attemptID)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "attempt_failed", "Tidak bisa memuat ujian", r)
		return
	}
	h.deps.Audit(r, &tenantID, h.deps.AuthFromContext(r).UserID, "exams.attempt.start", "exam_attempt", attemptID)
	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"attempt": attempt, "resumed": false})
}

// HandleGetAttempt returns the frozen paper, saved answers, and the live
// clock. This is the hot path on resume and refresh: one row plus responses,
// no joins over questions.
func (h *Handler) HandleGetAttempt(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	attemptID := r.PathValue("attemptId")

	var paperJSON []byte
	var examTitle, className string
	var policy ExamPolicy
	if err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT a.paper, e.title, COALESCE(cs.name, ''), e.proctoring_enabled, e.require_fullscreen,
		       e.block_tab_switch, e.block_copy_paste, e.max_violations,
		       e.show_result_immediately, e.max_score, e.passing_score
		  FROM exam_attempts a
		  JOIN exams e ON e.id = a.exam_id
		  JOIN students s ON s.id = a.student_id AND s.tenant_id = a.tenant_id
		  LEFT JOIN class_sections cs ON cs.id = s.class_section_id
		 WHERE a.id = $1 AND a.tenant_id = $2 AND a.student_id = $3`,
		attemptID, tenantID, studentID,
	).Scan(&paperJSON, &examTitle, &className, &policy.ProctoringEnabled, &policy.RequireFullscreen,
		&policy.BlockTabSwitch, &policy.BlockCopyPaste, &policy.MaxViolations,
		&policy.ShowResultImmediately, &policy.MaxScore, &policy.PassingScore); err != nil {
		h.notFoundOrError(w, r, err, "Sesi ujian tidak ditemukan")
		return
	}
	attempt, err := loadStudentAttempt(r.Context(), h.deps.DB, tenantID, studentID, attemptID)
	if err != nil {
		h.notFoundOrError(w, r, err, "Sesi ujian tidak ditemukan")
		return
	}
	responses, err := loadResponses(r.Context(), h.deps.DB, attemptID)
	if err != nil {
		h.deps.Logger.Error("load responses failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "attempt_failed", "Tidak bisa memuat jawaban tersimpan", r)
		return
	}
	var paper Paper
	if len(paperJSON) > 0 {
		_ = json.Unmarshal(paperJSON, &paper)
	}
	_, _ = h.deps.DB.ExecContext(r.Context(),
		`UPDATE exam_attempts SET last_seen_at = now() WHERE id = $1`, attemptID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{
		"attempt":   attempt,
		"examTitle": examTitle,
		"className": className,
		"policy":    policy,
		"paper":     paper,
		"responses": responses,
		// The client clock is never trusted for the countdown; it renders the
		// remaining time as deadlineAt minus this, and re-syncs on every save.
		"serverTime": time.Now().UTC().Format(time.RFC3339),
	})
}

// HandleSaveResponses is the autosave endpoint. One statement writes the whole
// batch via unnest, so a save costs a single round-trip no matter how many
// answers changed.
func (h *Handler) HandleSaveResponses(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	attemptID := r.PathValue("attemptId")
	attempt, err := loadStudentAttempt(r.Context(), h.deps.DB, tenantID, studentID, attemptID)
	if err != nil {
		h.notFoundOrError(w, r, err, "Sesi ujian tidak ditemukan")
		return
	}
	if gone, msg := attemptWritable(attempt); !gone {
		h.deps.WriteError(w, http.StatusConflict, "attempt_closed", msg, r)
		return
	}

	var req struct {
		Responses []savedResponseInput `json:"responses"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	batch := make([]savedResponseInput, 0, len(req.Responses))
	for _, resp := range req.Responses {
		if !isUUID(resp.QuestionID) {
			continue
		}
		if resp.SelectedIDs == nil {
			resp.SelectedIDs = []string{}
		}
		batch = append(batch, resp)
	}
	if len(batch) > 0 {
		payload, err := json.Marshal(batch)
		if err != nil {
			h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
			return
		}
		// The whole batch travels as one JSON parameter and is unpacked in
		// SQL — one round-trip, and no array marshalling that depends on
		// driver behaviour. A question id that is not part of this exam is
		// dropped by the JOIN instead of failing the entire save.
		if _, err := h.deps.DB.ExecContext(r.Context(), `
			INSERT INTO exam_responses (tenant_id, attempt_id, question_id, answer, selected_option_ids, flagged)
			SELECT $1, $2, q.id,
			       inp->>'answer',
			       CASE WHEN COALESCE(jsonb_array_length(inp->'selectedOptionIds'), 0) = 0 THEN NULL
			            ELSE ARRAY(SELECT jsonb_array_elements_text(inp->'selectedOptionIds'))::uuid[] END,
			       COALESCE((inp->>'flagged')::boolean, false)
			  FROM jsonb_array_elements($3::jsonb) AS inp
			  JOIN exam_questions q ON q.id = (inp->>'questionId')::uuid AND q.exam_id = $4
			ON CONFLICT (attempt_id, question_id) DO UPDATE
			SET answer = EXCLUDED.answer,
			    selected_option_ids = EXCLUDED.selected_option_ids,
			    flagged = EXCLUDED.flagged,
			    updated_at = now()`,
			tenantID, attemptID, string(payload), attempt.ExamID,
		); err != nil {
			h.deps.Logger.Error("save responses failed", "error", err)
			h.deps.WriteError(w, http.StatusInternalServerError, "save_failed", "Jawaban gagal disimpan", r)
			return
		}
	}

	_, _ = h.deps.DB.ExecContext(r.Context(),
		`UPDATE exam_attempts SET last_seen_at = now() WHERE id = $1`, attemptID)

	// Every save re-syncs the clock and the freeze state, so a student whose
	// attempt was frozen or unlocked elsewhere finds out within one save cycle.
	fresh, _ := loadStudentAttempt(r.Context(), h.deps.DB, tenantID, studentID, attemptID)
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{
		"savedAt":    time.Now().UTC().Format(time.RFC3339),
		"serverTime": time.Now().UTC().Format(time.RFC3339),
		"attempt":    fresh,
	})
}

// HandleReportEvents records integrity events and applies the freeze rule.
// The count lives on the server precisely because the browser reporting the
// violations is the thing being policed.
func (h *Handler) HandleReportEvents(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	attemptID := r.PathValue("attemptId")
	attempt, err := loadStudentAttempt(r.Context(), h.deps.DB, tenantID, studentID, attemptID)
	if err != nil {
		h.notFoundOrError(w, r, err, "Sesi ujian tidak ditemukan")
		return
	}
	if attempt.Status != "in_progress" {
		h.deps.WriteJSON(w, http.StatusOK, map[string]any{"attempt": attempt})
		return
	}

	var req struct {
		Events []struct {
			Type   string `json:"type"`
			Detail string `json:"detail"`
		} `json:"events"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if len(req.Events) > maxEventsPerReport {
		req.Events = req.Events[:maxEventsPerReport]
	}

	counted := 0
	for _, ev := range req.Events {
		t := strings.TrimSpace(ev.Type)
		if t == "" {
			continue
		}
		meta, _ := json.Marshal(map[string]string{"detail": ev.Detail})
		if _, err := h.deps.DB.ExecContext(r.Context(), `
			INSERT INTO exam_integrity_events (tenant_id, attempt_id, event_type, metadata)
			VALUES ($1, $2, $3, $4::jsonb)`, tenantID, attemptID, t, string(meta)); err != nil {
			h.deps.Logger.Error("record integrity event failed", "error", err)
			continue
		}
		if countedViolationTypes[t] {
			counted++
		}
	}

	if counted > 0 {
		// Increment and freeze in one statement so two concurrent reports
		// cannot both read the pre-increment count and skip the threshold.
		// max_violations = 0 means warn-only: record, never freeze.
		if _, err := h.deps.DB.ExecContext(r.Context(), `
			UPDATE exam_attempts a
			   SET violation_count = a.violation_count + $2,
			       frozen_at = CASE
			           WHEN a.frozen_at IS NOT NULL THEN a.frozen_at
			           WHEN e.max_violations > 0 AND a.violation_count + $2 >= e.max_violations THEN now()
			           ELSE NULL END
			  FROM exams e
			 WHERE a.id = $1 AND e.id = a.exam_id AND a.status = 'in_progress'`,
			attemptID, counted); err != nil {
			h.deps.Logger.Error("apply violations failed", "error", err)
		}
	}

	fresh, err := loadStudentAttempt(r.Context(), h.deps.DB, tenantID, studentID, attemptID)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "attempt_failed", "Tidak bisa memuat status ujian", r)
		return
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"attempt": fresh})
}

// HandleSubmitStatement stores the student's written explanation shown to the
// proctor on the frozen screen.
func (h *Handler) HandleSubmitStatement(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	attemptID := r.PathValue("attemptId")
	var req struct {
		Statement string `json:"statement"`
	}
	if err := h.readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	statement := strings.TrimSpace(req.Statement)
	if statement == "" {
		h.deps.WriteValidation(w, map[string]string{"statement": "Tulis penjelasanmu lebih dulu"}, r)
		return
	}
	if len(statement) > 2000 {
		statement = statement[:2000]
	}
	res, err := h.deps.DB.ExecContext(r.Context(), `
		UPDATE exam_attempts SET unlock_statement = $4
		 WHERE id = $1 AND tenant_id = $2 AND student_id = $3 AND frozen_at IS NOT NULL`,
		attemptID, tenantID, studentID, statement)
	if err != nil {
		h.deps.Logger.Error("save statement failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "save_failed", "Penjelasan gagal dikirim", r)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		h.deps.WriteError(w, http.StatusConflict, "not_frozen", "Sesi ujian ini tidak sedang terkunci", r)
		return
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "sent"})
}

// HandleSubmitAttempt closes the attempt and grades what can be graded.
func (h *Handler) HandleSubmitAttempt(w http.ResponseWriter, r *http.Request) {
	tenantID, studentID := h.requireStudent(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}
	attemptID := r.PathValue("attemptId")
	attempt, err := loadStudentAttempt(r.Context(), h.deps.DB, tenantID, studentID, attemptID)
	if err != nil {
		h.notFoundOrError(w, r, err, "Sesi ujian tidak ditemukan")
		return
	}
	if attempt.Status != "in_progress" {
		h.deps.WriteError(w, http.StatusConflict, "already_submitted", "Ujian ini sudah dikumpulkan", r)
		return
	}
	// A frozen attempt must not be submittable: the student is meant to wait
	// for the proctor, not to escape the freeze by handing in a blank paper.
	if attempt.FrozenAt != nil {
		h.deps.WriteError(w, http.StatusConflict, "attempt_frozen", "Ujian sedang terkunci — tunggu guru pengawas membukanya", r)
		return
	}

	var req struct {
		AutoSubmitted bool `json:"autoSubmitted"`
	}
	_ = h.readJSON(r, &req)

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "submit_failed", "Tidak bisa mengumpulkan ujian", r)
		return
	}
	defer tx.Rollback()

	result, err := gradeAndFinalize(r.Context(), tx, tenantID, studentID, attempt, req.AutoSubmitted)
	if err != nil {
		h.deps.Logger.Error("grade attempt failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "submit_failed", "Tidak bisa menilai ujian", r)
		return
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "submit_failed", "Tidak bisa mengumpulkan ujian", r)
		return
	}

	h.deps.Audit(r, &tenantID, h.deps.AuthFromContext(r).UserID, "exams.attempt.submit", "exam_attempt", attemptID)

	// Withholding the score is a display rule, not a storage one: it is
	// stripped from this response but kept on the attempt for the teacher.
	var showResult bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT e.show_result_immediately FROM exams e JOIN exam_attempts a ON a.exam_id = e.id WHERE a.id = $1`,
		attemptID).Scan(&showResult)
	if !showResult {
		result.Score, result.Passed = nil, nil
	}
	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"result": result, "showResult": showResult})
}

// attemptWritable reports whether answers may still be saved to this attempt.
func attemptWritable(a AttemptRow) (bool, string) {
	if a.Status != "in_progress" {
		return false, "Ujian ini sudah dikumpulkan"
	}
	if a.FrozenAt != nil {
		return false, "Ujian sedang terkunci — tunggu guru pengawas membukanya"
	}
	return true, ""
}

// notFoundOrError keeps "not yours" and "does not exist" indistinguishable so
// attempt ids cannot be probed.
func (h *Handler) notFoundOrError(w http.ResponseWriter, r *http.Request, err error, msg string) {
	if err == sql.ErrNoRows {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", msg, r)
		return
	}
	h.deps.Logger.Error("student exam lookup failed", "error", err)
	h.deps.WriteError(w, http.StatusInternalServerError, "lookup_failed", msg, r)
}
