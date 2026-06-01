package app

import (
	"database/sql"
	"encoding/json"
	"net/http"
)

func (a *App) handleCreateQuestionFromSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	auth := AuthFromContext(r.Context())

	var req struct {
		SlotID          string           `json:"slotId"`
		SectionID       *string          `json:"sectionId"`
		QuestionType    string           `json:"questionType"`
		Content         string           `json:"content"`
		Explanation     string           `json:"explanation"`
		CorrectAnswer   string           `json:"correctAnswer"`
		Rubric          json.RawMessage  `json:"rubric"`
		Points          *float64         `json:"points"`
		ScoringMode     string           `json:"scoringMode"`
		WrongPenaltyPct *float64         `json:"wrongPenaltyPct"`
		ShuffleOpts     *bool            `json:"shuffleOptionsOverride"`
		ForceLink       bool             `json:"forceLink"`
		Options         []questionOption `json:"options"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if req.SlotID == "" {
		writeValidationError(w, map[string]string{"slotId": "slotId is required"}, r)
		return
	}

	// Load slot defaults
	var (
		slotQType  sql.NullString
		slotPoints float64
	)
	err := a.db.QueryRowContext(r.Context(), `
		SELECT s.question_type, s.points
		  FROM exam_blueprint_slots s
		  JOIN exam_blueprints b ON b.id = s.exam_blueprint_id
		 WHERE s.id = $1 AND b.exam_id = $2 AND b.tenant_id = $3`,
		req.SlotID, examID, tenantID,
	).Scan(&slotQType, &slotPoints)
	if err != nil {
		writeValidationError(w, map[string]string{
			"slotId": "Slot not found for this exam",
		}, r)
		return
	}

	qType := req.QuestionType
	if qType == "" && slotQType.Valid {
		qType = slotQType.String
	}
	if qType == "" {
		qType = "multiple_choice"
	}
	points := slotPoints
	if req.Points != nil {
		points = *req.Points
	}
	scoringMode := req.ScoringMode
	if scoringMode == "" {
		scoringMode = "correct_all"
	}

	if errs := validateQuestionPayload(qType, req.Content, scoringMode, req.Options); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	if errs := a.validateSlotForExam(r.Context(), tenantID, examID, req.SlotID, req.ForceLink, ""); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	contentHash := hashContent(req.Content)
	if contentHash != "" {
		var dupExists bool
		_ = a.db.QueryRowContext(r.Context(),
			`SELECT EXISTS(SELECT 1 FROM exam_questions WHERE exam_id = $1 AND content_hash = $2)`,
			examID, contentHash,
		).Scan(&dupExists)
		if dupExists {
			writeValidationError(w, map[string]string{
				"content": "A question with the same text already exists in this exam",
			}, r)
			return
		}
	}

	sortOrder := 0
	_ = a.db.QueryRowContext(r.Context(),
		`SELECT COALESCE(MAX(sort_order), -1) + 1 FROM exam_questions WHERE exam_id = $1`, examID,
	).Scan(&sortOrder)

	// Override with section-unified position so the new slot-bound
	// question appends after the last existing block in its section
	// (groups + standalones interleaved), not after the last question
	// across the entire exam.
	if req.SectionID != nil && *req.SectionID != "" {
		sortOrder = nextSectionPosition(r.Context(), a.db, *req.SectionID)
	}

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create question", r)
		return
	}
	defer tx.Rollback()

	if req.ForceLink {
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE exam_questions SET blueprint_slot_id = NULL WHERE blueprint_slot_id = $1`,
			req.SlotID,
		); err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not clear prior slot link", r)
			return
		}
	}

	var id string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO exam_questions (
		    tenant_id, exam_id, section_id, question_type, content, explanation,
		    correct_answer, rubric, points, sort_order, scoring_mode,
		    wrong_penalty_pct, shuffle_options_override, content_hash, content_normalized, created_by,
		    blueprint_slot_id
		) VALUES (
		    $1, $2, NULLIF($3,'')::uuid, $4, $5, NULLIF($6,''),
		    NULLIF($7,''), NULLIF($8,'')::jsonb, $9, $10, $11,
		    $12, $13, NULLIF($14,''), NULLIF($15,''), $16, $17
		) RETURNING id`,
		tenantID, examID, ptrToString(req.SectionID), qType, req.Content, req.Explanation,
		req.CorrectAnswer, string(req.Rubric), points, sortOrder, scoringMode,
		req.WrongPenaltyPct, req.ShuffleOpts, contentHash, normalizeQuestionContent(req.Content), auth.UserID,
		req.SlotID,
	).Scan(&id)
	if err != nil {
		a.logger.Error("create question from slot failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create question", r)
		return
	}

	for i, opt := range req.Options {
		order := opt.SortOrder
		if order == 0 {
			order = i
		}
		if _, err := tx.ExecContext(r.Context(), `
			INSERT INTO exam_question_options
			    (tenant_id, question_id, content, is_correct, sort_order, points_weight)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			tenantID, id, opt.Content, opt.IsCorrect, order, opt.PointsWeight,
		); err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create option", r)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not finalize question", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "questions.create", "exam_question", id, r)
	a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.slot_filled", "exam_blueprint_slot", req.SlotID, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "slotId": req.SlotID})
}
