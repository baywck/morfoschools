package app

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strconv"
)

func (a *App) handleUpdateQuestion(w http.ResponseWriter, r *http.Request) {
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
	qid := r.PathValue("questionId")

	auth := AuthFromContext(r.Context())
	examID, ok := a.requireQuestionWriteAccess(w, r, tenantID, auth, qid)
	if !ok {
		return
	}

	var req struct {
		SectionID       *string           `json:"sectionId"`
		GroupID         *string           `json:"groupId"`
		StimulusID      *string           `json:"stimulusId"`
		QuestionType    *string           `json:"questionType"`
		Content         *string           `json:"content"`
		Explanation     *string           `json:"explanation"`
		CorrectAnswer   *string           `json:"correctAnswer"`
		Rubric          *json.RawMessage  `json:"rubric"`
		Points          *float64          `json:"points"`
		SortOrder       *int              `json:"sortOrder"`
		ScoringMode     *string           `json:"scoringMode"`
		WrongPenaltyPct *float64          `json:"wrongPenaltyPct"`
		ShuffleOpts     *bool             `json:"shuffleOptionsOverride"`
		BlueprintSlotID *string           `json:"blueprintSlotId"`
		ForceLink       bool              `json:"forceLink"`
		Options         *[]questionOption `json:"options"`
		// Phase 9.8 — inline kisi-kisi metadata writes through to the
		// bound slot. Frontend gates whether these fields are editable
		// (template-locked vs auto-blueprint).
		CompetencyCode        *string `json:"competencyCode"`
		CompetencyDescription *string `json:"competencyDescription"`
		Materi                *string `json:"materi"`
		Indikator             *string `json:"indikator"`
		CognitiveLevel        *string `json:"cognitiveLevel"`
		Difficulty            *string `json:"difficulty"`
		CPElementID           *string `json:"cpElementId"`
		CapaianPembelajaran   *string `json:"capaianPembelajaran"`
		ElemenCP              *string `json:"elemenCp"`
		TujuanPembelajaran    *string `json:"tujuanPembelajaran"`
		MateriPokok           *string `json:"materiPokok"`
		Kelas                 *string `json:"kelas"`
		Semester              *string `json:"semester"`
		IndikatorSoal         *string `json:"indikatorSoal"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if errs := a.validateTenantKisiKisiPayload(r.Context(), tenantID, slotPayload{
		CPElementID:         req.CPElementID,
		CapaianPembelajaran: req.CapaianPembelajaran,
		ElemenCP:            req.ElemenCP,
		TujuanPembelajaran:  req.TujuanPembelajaran,
		MateriPokok:         req.MateriPokok,
		Kelas:               req.Kelas,
		Semester:            req.Semester,
		IndikatorSoal:       req.IndikatorSoal,
		CognitiveLevel:      req.CognitiveLevel,
		Difficulty:          req.Difficulty,
		QuestionType:        req.QuestionType,
		Points:              req.Points,
	}); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	// Kisi-kisi axis (ADR-0012). When uses_kisi_kisi=true the caller
	// cannot null out blueprint_slot_id without first toggling kisi-kisi
	// off. New slot bindings must validate against the exam's blueprint.
	usesKisiKisi, err := a.loadExamUsesKisiKisi(r.Context(), tenantID, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "exam_lookup_failed", "Could not load exam state", r)
		return
	}
	if req.BlueprintSlotID != nil {
		if *req.BlueprintSlotID == "" {
			if usesKisiKisi {
				writeValidationError(w, map[string]string{
					"blueprintSlotId": "Cannot clear slot link while exam uses kisi-kisi",
				}, r)
				return
			}
		} else {
			if errs := a.validateSlotForExam(r.Context(), tenantID, examID, *req.BlueprintSlotID, req.ForceLink, qid); len(errs) > 0 {
				writeValidationError(w, errs, r)
				return
			}
		}
	}

	// Stimulus axis (ADR-0012) — mutex on update too. We compute the
	// post-state using current row values when the patch omits a field.
	var curStimulusID, curGroupID sql.NullString
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT stimulus_id::text, group_id::text FROM exam_questions
		  WHERE id = $1 AND tenant_id = $2`,
		qid, tenantID,
	).Scan(&curStimulusID, &curGroupID); err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	effStimulus := ""
	if curStimulusID.Valid {
		effStimulus = curStimulusID.String
	}
	if req.StimulusID != nil {
		effStimulus = *req.StimulusID
	}
	effGroup := ""
	if curGroupID.Valid {
		effGroup = curGroupID.String
	}
	if req.GroupID != nil {
		effGroup = *req.GroupID
	}
	if effStimulus != "" && effGroup != "" {
		writeValidationError(w, map[string]string{
			"stimulusId": "Cannot set both stimulusId and groupId; pick one",
		}, r)
		return
	}
	if req.StimulusID != nil && *req.StimulusID != "" {
		if errs := a.validateStimulusForExam(r.Context(), tenantID, examID, *req.StimulusID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}
	if req.GroupID != nil && *req.GroupID != "" {
		if errs := a.validateGroupForExam(r.Context(), tenantID, examID, *req.GroupID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// Load current question type + content for post-state validation and
	// duplicate-on-update checks.
	var curType, curContent, curScoringMode string
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT question_type, content, scoring_mode FROM exam_questions
		  WHERE id = $1 AND tenant_id = $2`,
		qid, tenantID,
	).Scan(&curType, &curContent, &curScoringMode); err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}

	// Validate optional section reassignment belongs to the same exam/tenant
	// (unless cleared). Without this check, a malicious caller can move a
	// question into an unrelated section by guessing UUIDs.
	if req.SectionID != nil && *req.SectionID != "" {
		var sectionExamID string
		if err := a.db.QueryRowContext(r.Context(),
			`SELECT exam_id FROM exam_sections WHERE id = $1 AND tenant_id = $2`,
			*req.SectionID, tenantID,
		).Scan(&sectionExamID); err != nil || sectionExamID != examID {
			writeValidationError(w, map[string]string{
				"sectionId": "Section does not belong to this exam",
			}, r)
			return
		}
	}

	// If options are provided in the patch, run the type-specific validation
	// against the post-state and check for duplicate content within the exam.
	effectiveContent := curContent
	if req.Content != nil {
		effectiveContent = *req.Content
	}
	effectiveScoringMode := curScoringMode
	if req.ScoringMode != nil {
		effectiveScoringMode = *req.ScoringMode
	}
	effectiveType := curType
	if req.QuestionType != nil && *req.QuestionType != "" {
		// QuestionType is locked when bound to a template slot.
		var slotID sql.NullString
		_ = a.db.QueryRowContext(r.Context(),
			`SELECT blueprint_slot_id::text FROM exam_questions
			  WHERE id = $1 AND tenant_id = $2`,
			qid, tenantID,
		).Scan(&slotID)
		if slotID.Valid && slotID.String != "" {
			var templateID sql.NullString
			_ = a.db.QueryRowContext(r.Context(), `
				SELECT b.template_id::text
				  FROM exam_blueprint_slots s
				  JOIN exam_blueprints b ON b.id = s.blueprint_id
				 WHERE s.id = $1 AND s.tenant_id = $2`,
				slotID.String, tenantID,
			).Scan(&templateID)
			if templateID.Valid && templateID.String != "" && *req.QuestionType != curType {
				writeValidationError(w, map[string]string{
					"questionType": "Type is locked from template; unlink the slot first",
				}, r)
				return
			}
		}
		switch *req.QuestionType {
		case "multiple_choice", "true_false", "short_answer", "essay":
			effectiveType = *req.QuestionType
		default:
			writeValidationError(w, map[string]string{
				"questionType": "Unsupported question type",
			}, r)
			return
		}
	}
	if req.Options != nil {
		if errs := validateQuestionPayload(effectiveType, effectiveContent, effectiveScoringMode, *req.Options); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	} else if req.Content != nil || req.ScoringMode != nil || req.QuestionType != nil {
		// No new options supplied. Validate against existing options so a
		// content/scoringMode/questionType patch alone cannot break invariants.
		existingOptions := a.loadOptions(r, qid)
		if errs := validateQuestionPayload(effectiveType, effectiveContent, effectiveScoringMode, existingOptions); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// Duplicate-on-update: if content is changing, ensure no other question
	// in this exam has the same content_hash.
	if req.Content != nil {
		newHash := hashContent(*req.Content)
		if newHash != "" {
			var dupExists bool
			_ = a.db.QueryRowContext(r.Context(),
				`SELECT EXISTS(
				    SELECT 1 FROM exam_questions
				     WHERE exam_id = $1 AND tenant_id = $2 AND content_hash = $3 AND id <> $4
				)`,
				examID, tenantID, newHash, qid,
			).Scan(&dupExists)
			if dupExists {
				writeValidationError(w, map[string]string{
					"content": "Another question with the same text already exists in this exam",
				}, r)
				return
			}
		}
	}

	// Validate scoringMode enum. The DB has CHECK constraints but surfacing
	// a structured field error is friendlier than a 500.
	if req.ScoringMode != nil {
		switch *req.ScoringMode {
		case "", "correct_all", "correct_one", "percentage":
		default:
			writeValidationError(w, map[string]string{
				"scoringMode": "Invalid scoring mode",
			}, r)
			return
		}
	}
	if req.WrongPenaltyPct != nil {
		if *req.WrongPenaltyPct < 0 || *req.WrongPenaltyPct > 1 {
			writeValidationError(w, map[string]string{
				"wrongPenaltyPct": "Must be between 0 and 1",
			}, r)
			return
		}
	}

	// Build the partial UPDATE.
	parts := []string{"updated_at = now()"}
	args := []any{}
	idx := 1
	add := func(col string, val any) {
		parts = append(parts, col+" = $"+strconv.Itoa(idx))
		args = append(args, val)
		idx++
	}

	if req.SectionID != nil {
		if *req.SectionID == "" {
			parts = append(parts, "section_id = NULL")
		} else {
			add("section_id", *req.SectionID)
		}
	}
	if req.Content != nil {
		add("content", *req.Content)
		add("content_hash", hashContent(*req.Content))
		add("content_normalized", normalizeQuestionContent(*req.Content))
	}
	if req.Explanation != nil {
		if *req.Explanation == "" {
			parts = append(parts, "explanation = NULL")
		} else {
			add("explanation", *req.Explanation)
		}
	}
	if req.CorrectAnswer != nil {
		if *req.CorrectAnswer == "" {
			parts = append(parts, "correct_answer = NULL")
		} else {
			add("correct_answer", *req.CorrectAnswer)
		}
	}
	if req.Rubric != nil {
		if len(*req.Rubric) == 0 || string(*req.Rubric) == "null" {
			parts = append(parts, "rubric = NULL")
		} else {
			add("rubric", string(*req.Rubric))
		}
	}
	if req.Points != nil {
		add("points", *req.Points)
	}
	if req.SortOrder != nil {
		add("sort_order", *req.SortOrder)
	}
	if req.ScoringMode != nil {
		add("scoring_mode", *req.ScoringMode)
	}
	if req.WrongPenaltyPct != nil {
		add("wrong_penalty_pct", *req.WrongPenaltyPct)
	}
	if req.ShuffleOpts != nil {
		add("shuffle_options_override", *req.ShuffleOpts)
	}
	if req.QuestionType != nil && *req.QuestionType != "" && effectiveType != curType {
		add("question_type", effectiveType)
	}
	if req.BlueprintSlotID != nil {
		if *req.BlueprintSlotID == "" {
			parts = append(parts, "blueprint_slot_id = NULL")
		} else {
			add("blueprint_slot_id", *req.BlueprintSlotID)
		}
	}
	if req.StimulusID != nil {
		if *req.StimulusID == "" {
			parts = append(parts, "stimulus_id = NULL")
		} else {
			add("stimulus_id", *req.StimulusID)
		}
	}
	if req.GroupID != nil {
		if *req.GroupID == "" {
			parts = append(parts, "group_id = NULL")
		} else {
			add("group_id", *req.GroupID)
		}
	}

	if len(args) == 0 && req.Options == nil && req.SectionID == nil && req.BlueprintSlotID == nil && req.StimulusID == nil && req.GroupID == nil &&
		req.CPElementID == nil && req.CapaianPembelajaran == nil && req.ElemenCP == nil && req.TujuanPembelajaran == nil &&
		req.MateriPokok == nil && req.Kelas == nil && req.Semester == nil && req.IndikatorSoal == nil &&
		req.CognitiveLevel == nil && req.Difficulty == nil {
		writeJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "no_change"})
		return
	}

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update question", r)
		return
	}
	defer tx.Rollback()

	// forceLink: clear any other question currently bound to the slot so
	// the partial unique index stays satisfied when we set the new link.
	if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" && req.ForceLink {
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE exam_questions SET blueprint_slot_id = NULL
			  WHERE blueprint_slot_id = $1 AND id <> $2`,
			*req.BlueprintSlotID, qid,
		); err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not relink slot", r)
			return
		}
	}

	if len(args) > 0 || req.SectionID != nil || req.BlueprintSlotID != nil || req.StimulusID != nil || req.GroupID != nil {
		q := "UPDATE exam_questions SET " + joinComma(parts) +
			" WHERE id = $" + strconv.Itoa(idx) +
			" AND tenant_id = $" + strconv.Itoa(idx+1)
		args = append(args, qid, tenantID)
		if _, err := tx.ExecContext(r.Context(), q, args...); err != nil {
			a.logger.Error("update question failed", "error", err)
			writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update question", r)
			return
		}
	}

	// Replace-on-update for options. The audit identified that the previous
	// PATCH silently dropped the options field, so MCQ option text/correctness
	// edits never persisted. We delete-then-insert inside the same tx so an
	// invalid set rolls back cleanly. Validation already ran above against
	// the post-state, so by this point the new set is known-valid.
	if req.Options != nil {
		if _, err := tx.ExecContext(r.Context(),
			`DELETE FROM exam_question_options WHERE question_id = $1 AND tenant_id = $2`,
			qid, tenantID,
		); err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not replace options", r)
			return
		}
		for i, opt := range *req.Options {
			order := opt.SortOrder
			if order == 0 {
				order = i
			}
			_, err := tx.ExecContext(r.Context(), `
				INSERT INTO exam_question_options
				    (tenant_id, question_id, content, is_correct, sort_order, points_weight)
				VALUES ($1, $2, $3, $4, $5, $6)`,
				tenantID, qid, opt.Content, opt.IsCorrect, order, opt.PointsWeight,
			)
			if err != nil {
				writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not insert option", r)
				return
			}
		}
	}

	// Phase 9.8: inline kisi-kisi field writeback. When the question is
	// bound to a slot AND the patch carries pedagogical metadata, write
	// it through to the slot row. We resolve the post-state slot id
	// (request override or current binding) before the commit so the
	// audit trail reflects the right target.
	slotPatch := slotPayload{
		CPElementID:         req.CPElementID,
		CapaianPembelajaran: req.CapaianPembelajaran,
		ElemenCP:            req.ElemenCP,
		TujuanPembelajaran:  req.TujuanPembelajaran,
		MateriPokok:         req.MateriPokok,
		Kelas:               req.Kelas,
		Semester:            req.Semester,
		IndikatorSoal:       req.IndikatorSoal,
		CognitiveLevel:      req.CognitiveLevel,
		Difficulty:          req.Difficulty,
	}
	if slotPayloadHasMeta(slotPatch) {
		effectiveSlotID := ""
		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
			effectiveSlotID = *req.BlueprintSlotID
		} else {
			var curSlot sql.NullString
			_ = tx.QueryRowContext(r.Context(),
				`SELECT blueprint_slot_id::text FROM exam_questions WHERE id = $1 AND tenant_id = $2`,
				qid, tenantID,
			).Scan(&curSlot)
			if curSlot.Valid {
				effectiveSlotID = curSlot.String
			}
		}
		if effectiveSlotID != "" {
			sq, sargs := buildSlotUpdateSQL("exam_blueprint_slots", effectiveSlotID, slotPatch)
			if sq != "" {
				if _, err := tx.ExecContext(r.Context(), sq, sargs...); err != nil {
					a.logger.Error("slot writeback failed", "error", err)
					writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not patch slot metadata", r)
					return
				}
				a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.slot_updated", "exam_blueprint_slot", effectiveSlotID, r)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not finalize question update", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "questions.update", "exam_question", qid, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "updated"})
}

// --- Delete question ---
