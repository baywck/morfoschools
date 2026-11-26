package exams

import (
	"net/http"
	"strconv"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
	"morfoschools/backend/internal/platform/httpx"
)

type examRow struct {
	ID                    string  `json:"id"`
	Title                 string  `json:"title"`
	Description           *string `json:"description"`
	SubjectID             *string `json:"subjectId"`
	SubjectName           *string `json:"subjectName,omitempty"`
	GradeLevel            *string `json:"gradeLevel"`
	ExamType              string  `json:"examType"`
	DurationMinutes       *int    `json:"durationMinutes"`
	MaxScore              float64 `json:"maxScore"`
	PassingScore          float64 `json:"passingScore"`
	Status                string  `json:"status"`
	UsesKisiKisi          bool    `json:"usesKisiKisi"`
	ShuffleQuestions      bool    `json:"shuffleQuestions"`
	ShuffleOptions        bool    `json:"shuffleOptions"`
	ShowResultImmediately bool    `json:"showResultImmediately"`
	MaxAttempts           int     `json:"maxAttempts"`
	ProctoringEnabled     bool    `json:"proctoringEnabled"`
	RequireFullscreen     bool    `json:"requireFullscreen"`
	BlockTabSwitch        bool    `json:"blockTabSwitch"`
	BlockCopyPaste        bool    `json:"blockCopyPaste"`
	MaxViolations         int     `json:"maxViolations"`
	PublishedAt           *string `json:"publishedAt"`
	CreatedAt             string  `json:"createdAt"`
	QuestionCount         int     `json:"questionCount"`
	TotalPoints           float64 `json:"totalPoints"`
	CanAccess             bool    `json:"canAccess"`
	CanWrite              bool    `json:"canWrite"`
	CanDelete             bool    `json:"canDelete"`
}

// isAdminOverrideRole returns true if the auth context can override the
// draft-only kisi-kisi-toggle transition gate. Platform / master admins
// are the escape hatch; tenant admins are not enough since flipping the
// kisi-kisi enforcement on a published exam silently changes the
// publish-coverage contract for students who already started.
func isAdminOverrideRole(auth AuthContext) bool {
	return collabdomain.IsAdminOverrideRole(false, auth.Roles)
}

func (h *Handler) HandleListExams(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")
	subjectID := httpx.QueryString(r, "subjectId", "")
	auth := h.deps.AuthFromContext(r)

	appendExamListAccessFilter := func(query *string, args *[]any, argIdx *int) {
		if h.deps.IsTenantAdmin(auth) {
			return
		}
		if auth.UserID == "" {
			*query += ` AND false`
			return
		}
		ownerArg := *argIdx
		*args = append(*args, auth.UserID)
		*argIdx++
		collabArg := *argIdx
		*args = append(*args, auth.UserID)
		*argIdx++
		subjectUserArg := *argIdx
		*args = append(*args, auth.UserID)
		*argIdx++
		*query += ` AND (
			e.owner_user_id = $` + strconv.Itoa(ownerArg) + `
			OR EXISTS (SELECT 1 FROM exam_collaborators ec WHERE ec.exam_id = e.id AND ec.user_id = $` + strconv.Itoa(collabArg) + `)
			OR EXISTS (
				SELECT 1 FROM teacher_subjects ts
				  JOIN teachers t ON t.id = ts.teacher_id
				 WHERE t.user_id = $` + strconv.Itoa(subjectUserArg) + `
				   AND ts.tenant_id = e.tenant_id
				   AND ts.subject_id = e.subject_id
				   AND ts.status = 'active'
				   AND t.status = 'active'
			)
		)`
	}

	countQuery := `SELECT COUNT(*) FROM exams e WHERE e.tenant_id = $1`
	args := []any{tenantID}
	argIdx := 2
	appendExamListAccessFilter(&countQuery, &args, &argIdx)
	if search != "" {
		countQuery += ` AND e.title ILIKE $` + strconv.Itoa(argIdx)
		args = append(args, "%"+search+"%")
		argIdx++
	}
	if status != "" {
		countQuery += ` AND e.status = $` + strconv.Itoa(argIdx)
		args = append(args, status)
		argIdx++
	}
	if subjectID != "" {
		countQuery += ` AND e.subject_id = $` + strconv.Itoa(argIdx)
		args = append(args, subjectID)
		argIdx++
	}

	var total int
	if err := h.deps.DB.QueryRowContext(r.Context(), countQuery, args...).Scan(&total); err != nil {
		h.deps.Logger.Error("count exams failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "exams_lookup_failed", "Could not load exams", r)
		return
	}

	// Aggregate question count + total points in the same query — admins
	// see this on the list view, no need for an N+1 follow-up.
	query := `
		SELECT e.id, e.title, e.description, e.subject_id, s.name AS subject_name, e.grade_level,
		       e.exam_type, e.duration_minutes, e.max_score, e.passing_score,
		       e.status, e.uses_kisi_kisi,
		       e.shuffle_questions, e.shuffle_options, e.show_result_immediately,
		       e.max_attempts, e.proctoring_enabled, e.require_fullscreen,
		       e.block_tab_switch, e.block_copy_paste, e.max_violations,
		       e.published_at, e.created_at,
		       COALESCE((SELECT COUNT(*) FROM exam_questions q WHERE q.exam_id = e.id AND q.tenant_id = e.tenant_id), 0) AS question_count,
		       COALESCE((SELECT SUM(points) FROM exam_questions q WHERE q.exam_id = e.id AND q.tenant_id = e.tenant_id), 0) AS total_points
		  FROM exams e
		  LEFT JOIN subjects s ON s.id = e.subject_id
		 WHERE e.tenant_id = $1`

	args = []any{tenantID}
	argIdx = 2
	appendExamListAccessFilter(&query, &args, &argIdx)
	if search != "" {
		query += ` AND e.title ILIKE $` + strconv.Itoa(argIdx)
		args = append(args, "%"+search+"%")
		argIdx++
	}
	if status != "" {
		query += ` AND e.status = $` + strconv.Itoa(argIdx)
		args = append(args, status)
		argIdx++
	}
	if subjectID != "" {
		query += ` AND e.subject_id = $` + strconv.Itoa(argIdx)
		args = append(args, subjectID)
		argIdx++
	}
	query += ` ORDER BY e.created_at DESC LIMIT $` + strconv.Itoa(argIdx) +
		` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, p.PageSize, p.Offset)

	rows, err := h.deps.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		h.deps.Logger.Error("list exams failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "exams_lookup_failed", "Could not load exams", r)
		return
	}
	defer rows.Close()

	out := make([]examRow, 0)
	ids := make([]string, 0)
	for rows.Next() {
		var e examRow
		if err := rows.Scan(
			&e.ID, &e.Title, &e.Description, &e.SubjectID, &e.SubjectName, &e.GradeLevel,
			&e.ExamType, &e.DurationMinutes, &e.MaxScore, &e.PassingScore,
			&e.Status, &e.UsesKisiKisi,
			&e.ShuffleQuestions, &e.ShuffleOptions, &e.ShowResultImmediately,
			&e.MaxAttempts, &e.ProctoringEnabled, &e.RequireFullscreen,
			&e.BlockTabSwitch, &e.BlockCopyPaste, &e.MaxViolations,
			&e.PublishedAt, &e.CreatedAt, &e.QuestionCount, &e.TotalPoints,
		); err != nil {
			continue
		}
		out = append(out, e)
		ids = append(ids, e.ID)
	}

	access := h.deps.ExamAccessBatch(r, tenantID, auth, ids)
	for i := range out {
		acc := access[out[i].ID]
		out[i].CanAccess = acc.CanRead
		out[i].CanWrite = acc.CanWrite
		out[i].CanDelete = acc.CanDelete
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(out, p, total))
}

func (h *Handler) HandleGetExam(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	examID := r.PathValue("id")
	if examID == "" {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Exam ID is required", r)
		return
	}
	if !h.deps.RequireExamAccess(w, r, examID, ActionRead) {
		return
	}

	var e examRow
	err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT e.id, e.title, e.description, e.subject_id, s.name AS subject_name, e.grade_level,
		       e.exam_type, e.duration_minutes, e.max_score, e.passing_score,
		       e.status, e.uses_kisi_kisi,
		       e.shuffle_questions, e.shuffle_options, e.show_result_immediately,
		       e.max_attempts, e.proctoring_enabled, e.require_fullscreen,
		       e.block_tab_switch, e.block_copy_paste, e.max_violations,
		       e.published_at, e.created_at,
		       COALESCE((SELECT COUNT(*) FROM exam_questions q WHERE q.exam_id = e.id AND q.tenant_id = e.tenant_id), 0),
		       COALESCE((SELECT SUM(points) FROM exam_questions q WHERE q.exam_id = e.id AND q.tenant_id = e.tenant_id), 0)
		  FROM exams e
		  LEFT JOIN subjects s ON s.id = e.subject_id
		 WHERE e.id = $1 AND e.tenant_id = $2`,
		examID, tenantID,
	).Scan(
		&e.ID, &e.Title, &e.Description, &e.SubjectID, &e.SubjectName, &e.GradeLevel,
		&e.ExamType, &e.DurationMinutes, &e.MaxScore, &e.PassingScore,
		&e.Status, &e.UsesKisiKisi,
		&e.ShuffleQuestions, &e.ShuffleOptions, &e.ShowResultImmediately,
		&e.MaxAttempts, &e.ProctoringEnabled, &e.RequireFullscreen,
		&e.BlockTabSwitch, &e.BlockCopyPaste, &e.MaxViolations,
		&e.PublishedAt, &e.CreatedAt, &e.QuestionCount, &e.TotalPoints,
	)
	if err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Exam not found", r)
		return
	}
	access := h.deps.ExamAccessBatch(r, tenantID, h.deps.AuthFromContext(r), []string{e.ID})
	acc := access[e.ID]
	e.CanAccess = true // verified by requireExamAccess above
	e.CanWrite = acc.CanWrite
	e.CanDelete = acc.CanDelete
	h.deps.WriteJSON(w, http.StatusOK, e)
}
