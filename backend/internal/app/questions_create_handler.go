package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

func (a *App) handleCreateQuestion(w http.ResponseWriter, r *http.Request) {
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

	// Layered access check (ADR-0009). Replaces prior subject-only gate.
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	auth := AuthFromContext(r.Context())

	var req struct {
		SectionID       *string          `json:"sectionId"`
		GroupID         *string          `json:"groupId"`
		StimulusID      *string          `json:"stimulusId"`
		QuestionType    string           `json:"questionType"`
		Content         string           `json:"content"`
		Explanation     string           `json:"explanation"`
		CorrectAnswer   string           `json:"correctAnswer"`
		Rubric          json.RawMessage  `json:"rubric"`
		Points          *float64         `json:"points"`
		SortOrder       *int             `json:"sortOrder"`
		ScoringMode     string           `json:"scoringMode"`
		WrongPenaltyPct *float64         `json:"wrongPenaltyPct"`
		ShuffleOpts     *bool            `json:"shuffleOptionsOverride"`
		BlueprintSlotID *string          `json:"blueprintSlotId"`
		ForceLink       bool             `json:"forceLink"`
		Options         []questionOption `json:"options"`
		// Phase 9.8 — inline kisi-kisi metadata. When uses_kisi_kisi=true
		// and no slot is supplied we auto-create one carrying these
		// pedagogical fields. When a slot is supplied these are written
		// through to the slot row in the same transaction.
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

	if errs := validateQuestionPayload(req.QuestionType, req.Content, req.ScoringMode, req.Options); len(errs) > 0 {
		writeValidationError(w, errs, r)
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
		QuestionType:        &req.QuestionType,
		Points:              req.Points,
	}); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	// Section is mandatory (Phase 9.8). Fall back to the exam's first
	// section when the client does not specify one — belt-and-suspenders
	// for older clients that haven't migrated to the new canvas.
	if req.SectionID == nil || *req.SectionID == "" {
		var fallback string
		if err := a.db.QueryRowContext(r.Context(), `
			SELECT id FROM exam_sections
			 WHERE exam_id = $1 AND tenant_id = $2
			 ORDER BY sort_order ASC, created_at ASC
			 LIMIT 1`,
			examID, tenantID,
		).Scan(&fallback); err != nil {
			writeValidationError(w, map[string]string{
				"sectionId": "Exam has no sections; create one before adding questions",
			}, r)
			return
		}
		req.SectionID = &fallback
	}
	// Validate the section actually belongs to this exam (and tenant).
	var sectionExamID string
	if err := a.db.QueryRowContext(r.Context(),
		`SELECT exam_id::text FROM exam_sections WHERE id = $1 AND tenant_id = $2`,
		*req.SectionID, tenantID,
	).Scan(&sectionExamID); err != nil || sectionExamID != examID {
		writeValidationError(w, map[string]string{
			"sectionId": "Section does not belong to this exam",
		}, r)
		return
	}

	// Stimulus axis is mutex (ADR-0012). A question carries a stimulus
	// through stimulus_id (direct) OR group_id (group-mediated snapshot),
	// never both. The DB has a CHECK constraint as defence in depth; here
	// we surface a structured 422 instead of letting the constraint hit.
	hasStimulus := req.StimulusID != nil && *req.StimulusID != ""
	hasGroup := req.GroupID != nil && *req.GroupID != ""
	if hasStimulus && hasGroup {
		writeValidationError(w, map[string]string{
			"stimulusId": "Cannot set both stimulusId and groupId; pick one",
		}, r)
		return
	}
	if hasStimulus {
		if errs := a.validateStimulusForExam(r.Context(), tenantID, examID, *req.StimulusID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}
	if hasGroup {
		if errs := a.validateGroupForExam(r.Context(), tenantID, examID, *req.GroupID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// Kisi-kisi axis (ADR-0012, refined Phase 9.8). When uses_kisi_kisi=true:
	//
	//   - If the request points at an existing slot, validate it.
	//   - Otherwise we auto-create a slot below carrying the inline
	//     pedagogical fields. The blueprint itself is auto-created via
	//     ensureExamBlueprint when missing. This replaces the old
	//     "must load template before authoring" gate.
	//
	// When uses_kisi_kisi=false the link is optional and we leave the
	// behaviour untouched.
	usesKisiKisi, err := a.loadExamUsesKisiKisi(r.Context(), tenantID, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "exam_lookup_failed", "Could not load exam state", r)
		return
	}
	if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
		if errs := a.validateSlotForExam(r.Context(), tenantID, examID, *req.BlueprintSlotID, req.ForceLink, ""); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	points := 1.0
	if req.Points != nil {
		points = *req.Points
	}
	scoringMode := req.ScoringMode
	if scoringMode == "" {
		scoringMode = "correct_all"
	}
	sortOrder := 0
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	} else {
		sortOrder = resolveQuestionPosition(
			r.Context(), a.db,
			examID,
			ptrToString(req.SectionID),
			ptrToString(req.GroupID),
		)
	}
	contentHash := hashContent(req.Content)

	// Block duplicate question content within the same exam (committed rows).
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

	tx, err := a.db.BeginTx(r.Context(), nil)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create question", r)
		return
	}
	defer tx.Rollback()

	// Auto-blueprint + auto-slot path (Phase 9.8). When the exam tracks
	// kisi-kisi but the request does not point at an existing slot, we
	// ensure a blueprint exists and append a new slot carrying the
	// inline metadata fields. The newly-minted slot id is then used as
	// the question's binding.
	slotIDForInsert := ""
	if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
		slotIDForInsert = *req.BlueprintSlotID
	} else if usesKisiKisi {
		blueprintID, berr := a.ensureExamBlueprint(r.Context(), tx, tenantID, examID)
		if berr != nil {
			a.logger.Error("ensure blueprint failed", "error", berr)
			writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not initialize kisi-kisi blueprint", r)
			return
		}
		newSlotID, serr := a.appendBlueprintSlot(r.Context(), tx, blueprintID, slotPayload{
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
			QuestionType:        &req.QuestionType,
			Points:              &points,
		})
		if serr != nil {
			a.logger.Error("append blueprint slot failed", "error", serr)
			writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create slot for kisi-kisi question", r)
			return
		}
		slotIDForInsert = newSlotID
	}

	var id string
	err = tx.QueryRowContext(r.Context(), `
		INSERT INTO exam_questions (
		    tenant_id, exam_id, section_id, question_type, content, explanation,
		    correct_answer, rubric, points, sort_order, scoring_mode,
		    wrong_penalty_pct, shuffle_options_override, content_hash, content_normalized, created_by,
		    blueprint_slot_id, stimulus_id, group_id
		) VALUES (
		    $1, $2, NULLIF($3,'')::uuid, $4, $5, NULLIF($6,''),
		    NULLIF($7,''), NULLIF($8,'')::jsonb, $9, $10, $11,
		    $12, $13, NULLIF($14,''), NULLIF($15,''), $16,
		    NULLIF($17,'')::uuid, NULLIF($18,'')::uuid, NULLIF($19,'')::uuid
		) RETURNING id`,
		tenantID, examID, ptrToString(req.SectionID), req.QuestionType, req.Content, req.Explanation,
		req.CorrectAnswer, string(req.Rubric), points, sortOrder, scoringMode,
		req.WrongPenaltyPct, req.ShuffleOpts, contentHash, normalizeQuestionContent(req.Content), auth.UserID,
		slotIDForInsert,
		ptrToString(req.StimulusID), ptrToString(req.GroupID),
	).Scan(&id)
	if err != nil {
		a.logger.Error("create question failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create question", r)
		return
	}

	// If forceLink was used on an existing slot, clear any other question
	// previously linked to it so the partial unique index stays satisfied.
	if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" && req.ForceLink {
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE exam_questions SET blueprint_slot_id = NULL
			  WHERE blueprint_slot_id = $1 AND id <> $2`,
			*req.BlueprintSlotID, id,
		); err != nil {
			writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not relink slot", r)
			return
		}
	}

	// When the request supplies an existing slot AND inline kisi-kisi
	// fields, write them through to the slot so the metadata stays in
	// sync with the question. Slots from auto-blueprints carry no lock,
	// slots from template clones carry their template metadata; the
	// frontend gates whether the inputs are editable.
	if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
		inlinePatch := slotPayload{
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
		if slotPayloadHasMeta(inlinePatch) {
			q, args := buildSlotUpdateSQL("exam_blueprint_slots", *req.BlueprintSlotID, inlinePatch)
			if q != "" {
				if _, err := tx.ExecContext(r.Context(), q, args...); err != nil {
					writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not patch slot metadata", r)
					return
				}
			}
		}
	}

	// Insert options in the same transaction so a failure rolls back the
	// question too. The trigger fn_exam_question_recount_correct will fire
	// per-row and update correct_count automatically.
	for i, opt := range req.Options {
		order := opt.SortOrder
		if order == 0 {
			order = i
		}
		_, err := tx.ExecContext(r.Context(), `
			INSERT INTO exam_question_options
			    (tenant_id, question_id, content, is_correct, sort_order, points_weight)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			tenantID, id, opt.Content, opt.IsCorrect, order, opt.PointsWeight,
		)
		if err != nil {
			a.logger.Error("create option failed", "error", err)
			writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create option", r)
			return
		}
	}

	if err := tx.Commit(); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not finalize question", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "questions.create", "exam_question", id, r)
	resp := map[string]any{"id": id}
	if slotIDForInsert != "" {
		resp["slotId"] = slotIDForInsert
		a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.slot_filled", "exam_blueprint_slot", slotIDForInsert, r)
	}
	writeJSON(w, http.StatusCreated, resp)
}

// validateQuestionPayload returns a fields map suitable for writeValidationError.
// Empty map = clean.
func validateQuestionPayload(qType, content, scoringMode string, options []questionOption) map[string]string {
	errs := map[string]string{}
	if strings.TrimSpace(content) == "" {
		errs["content"] = "Content is required"
	}
	switch qType {
	case "multiple_choice":
		if len(options) != 5 {
			errs["options"] = "Multiple choice requires exactly 5 options"
		}
		correct := 0
		for _, o := range options {
			if o.IsCorrect {
				correct++
			}
		}
		if correct != 1 {
			errs["options"] = "Multiple choice must have exactly one correct option"
		}
		if scoringMode != "" && scoringMode != "correct_all" && scoringMode != "correct_one" && scoringMode != "percentage" {
			errs["scoringMode"] = "Invalid scoring mode"
		}
	case "true_false":
		if len(options) != 2 {
			errs["options"] = "True/False requires exactly 2 options"
		}
		correct := 0
		for _, o := range options {
			if o.IsCorrect {
				correct++
			}
		}
		if correct != 1 {
			errs["options"] = "True/False must have exactly one correct option"
		}
	case "short_answer", "essay":
		// Free-text. No options. correctAnswer / rubric optional.
		if len(options) > 0 {
			errs["options"] = "This question type does not accept options"
		}
	case "":
		errs["questionType"] = "questionType is required"
	default:
		errs["questionType"] = "Unsupported question type"
	}
	return errs
}

// --- Update question ---

// loadExamUsesKisiKisi returns the uses_kisi_kisi column for an exam in
// the given tenant. Used by question handlers to decide whether to
// require a slot binding (true) or to allow free questions (false).
func (a *App) loadExamUsesKisiKisi(ctx context.Context, tenantID, examID string) (bool, error) {
	var uses bool
	err := a.db.QueryRowContext(ctx,
		`SELECT uses_kisi_kisi FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&uses)
	if err != nil {
		return false, err
	}
	return uses, nil
}

// ensureExamBlueprint returns the exam's blueprint id, creating an
// ad-hoc one (no template_id, created_via='manual') when missing.
// Runs inside the supplied transaction so the question insert and
// blueprint creation share a fate.
//
// Phase 9.8 — the new UX flips kisi-kisi=on without forcing the user
// to load a template. Slots are minted as questions are authored.
func (a *App) ensureExamBlueprint(ctx context.Context, tx *sql.Tx, tenantID, examID string) (string, error) {
	var blueprintID string
	err := tx.QueryRowContext(ctx,
		`SELECT id::text FROM exam_blueprints WHERE exam_id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&blueprintID)
	if err == nil {
		return blueprintID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}

	// Pick a Kurikulum Merdeka default. New kisi-kisi/blueprint flows are
	// Merdeka-first; legacy K13 rows remain readable only for historical
	// compatibility.
	var curriculumID string
	if err := tx.QueryRowContext(ctx,
		`SELECT id::text FROM curricula WHERE code = 'merdeka' LIMIT 1`,
	).Scan(&curriculumID); err != nil {
		return "", err
	}

	var examTitle string
	_ = tx.QueryRowContext(ctx,
		`SELECT title FROM exams WHERE id = $1 AND tenant_id = $2`,
		examID, tenantID,
	).Scan(&examTitle)
	if examTitle == "" {
		examTitle = "Kisi-Kisi"
	}

	if err := tx.QueryRowContext(ctx, `
		INSERT INTO exam_blueprints (
		    tenant_id, exam_id, source_template_id, source_template_version,
		    created_via, title, description, curriculum_id,
		    blueprint_type, total_slots, total_points, strict_coverage, status
		) VALUES ($1, $2, NULL, NULL, 'manual', $3, NULL, $4,
		          'reguler', 0, 0, false, 'draft')
		RETURNING id::text`,
		tenantID, examID, examTitle, curriculumID,
	).Scan(&blueprintID); err != nil {
		return "", err
	}
	return blueprintID, nil
}

// appendBlueprintSlot inserts a new slot at the end of the blueprint
// and returns its id. Runs inside the supplied transaction. Used by
// the auto-blueprint path in handleCreateQuestion to mint a slot
// carrying the question's inline kisi-kisi metadata.
func (a *App) appendBlueprintSlot(ctx context.Context, tx *sql.Tx, blueprintID string, p slotPayload) (string, error) {
	var nextPos int
	if err := tx.QueryRowContext(ctx,
		`SELECT COALESCE(MAX(position), -1) + 1 FROM exam_blueprint_slots WHERE exam_blueprint_id = $1`,
		blueprintID,
	).Scan(&nextPos); err != nil {
		return "", err
	}
	q, args := buildSlotInsertSQL("exam_blueprint_slots", "exam_blueprint_id", blueprintID, nextPos, p)
	var id string
	if err := tx.QueryRowContext(ctx, q, args...).Scan(&id); err != nil {
		return "", err
	}
	// Refresh totals so the coverage badge stays accurate without a
	// follow-up reload race.
	if _, err := tx.ExecContext(ctx, `
		UPDATE exam_blueprints SET
		    total_slots  = (SELECT COUNT(*) FROM exam_blueprint_slots WHERE exam_blueprint_id = $1),
		    total_points = (SELECT COALESCE(SUM(points), 0) FROM exam_blueprint_slots WHERE exam_blueprint_id = $1),
		    updated_at = now()
		 WHERE id = $1`, blueprintID,
	); err != nil {
		return "", err
	}
	return id, nil
}

// slotPayloadHasMeta reports whether the inline kisi-kisi fields on a
// slot payload are non-empty. Used to decide whether handleUpdate /
// handleCreate question handlers should write through to the slot.
func slotPayloadHasMeta(p slotPayload) bool {
	if p.CPElementID != nil || p.CapaianPembelajaran != nil || p.ElemenCP != nil || p.TujuanPembelajaran != nil {
		return true
	}
	if p.MateriPokok != nil || p.Kelas != nil || p.Semester != nil || p.IndikatorSoal != nil {
		return true
	}
	if p.CognitiveLevel != nil || p.Difficulty != nil {
		return true
	}
	return false
}

// validateStimulusForExam ensures the stimulus exists in the tenant
// and is reachable from this exam (lifecycle=shared OR exam_scoped
// belonging to this exam). Returns a fields map (empty when valid).
func (a *App) validateStimulusForExam(
	ctx context.Context, tenantID, examID, stimulusID string,
) map[string]string {
	errs := map[string]string{}
	var lifecycle string
	var parentExamID sql.NullString
	err := a.db.QueryRowContext(ctx,
		`SELECT lifecycle, parent_exam_id::text FROM stimuli WHERE id = $1 AND tenant_id = $2`,
		stimulusID, tenantID,
	).Scan(&lifecycle, &parentExamID)
	if err != nil {
		errs["stimulusId"] = "Stimulus not found in this tenant"
		return errs
	}
	switch lifecycle {
	case "shared":
		return errs
	case "exam_scoped":
		if !parentExamID.Valid || parentExamID.String != examID {
			errs["stimulusId"] = "Exam-scoped stimulus belongs to a different exam"
		}
		return errs
	default:
		errs["stimulusId"] = "Stimulus is archived; pick another"
		return errs
	}
}

// validateGroupForExam ensures the question group belongs to this exam
// (and tenant). Returns a fields map (empty when valid).
func (a *App) validateGroupForExam(
	ctx context.Context, tenantID, examID, groupID string,
) map[string]string {
	errs := map[string]string{}
	var groupExamID string
	err := a.db.QueryRowContext(ctx,
		`SELECT exam_id::text FROM exam_question_groups WHERE id = $1 AND tenant_id = $2`,
		groupID, tenantID,
	).Scan(&groupExamID)
	if err != nil {
		errs["groupId"] = "Group not found in this tenant"
		return errs
	}
	if groupExamID != examID {
		errs["groupId"] = "Group belongs to a different exam"
	}
	return errs
}

// validateSlotForExam ensures the slot belongs to the exam's blueprint,
// is not currently filled by a different question, and matches the
// exam's tenant. Pass `excludeQuestionID` when validating during update
// so the question's own existing link doesn't trigger the filled check.
func (a *App) validateSlotForExam(
	ctx context.Context, tenantID, examID, slotID string, forceLink bool, excludeQuestionID string,
) map[string]string {
	errs := map[string]string{}
	var slotExamID, blueprintStatus string
	err := a.db.QueryRowContext(ctx, `
		SELECT b.exam_id::text, b.status
		  FROM exam_blueprint_slots s
		  JOIN exam_blueprints b ON b.id = s.exam_blueprint_id
		 WHERE s.id = $1 AND b.tenant_id = $2`,
		slotID, tenantID,
	).Scan(&slotExamID, &blueprintStatus)
	if err != nil {
		errs["blueprintSlotId"] = "Slot not found in this tenant's blueprints"
		return errs
	}
	if slotExamID != examID {
		errs["blueprintSlotId"] = "Slot belongs to a different exam"
		return errs
	}
	if blueprintStatus == "locked" {
		errs["blueprintSlotId"] = "Blueprint is locked (parent exam is published)"
		return errs
	}
	// Filled check unless forceLink: at most one question per slot per
	// the partial unique index. forceLink lets the caller swap atomically.
	if !forceLink {
		var existing string
		_ = a.db.QueryRowContext(ctx,
			`SELECT id::text FROM exam_questions WHERE blueprint_slot_id = $1 LIMIT 1`,
			slotID,
		).Scan(&existing)
		if existing != "" && existing != excludeQuestionID {
			errs["blueprintSlotId"] = "Slot already has a question. Pass forceLink=true to swap."
			return errs
		}
	}
	return errs
}

// handleCreateQuestionFromSlot is the slot-first authoring entry point
// (ADR-0011). It mirrors handleCreateQuestion but the slot's
// pedagogical metadata (questionType, points) is the source of truth
// when not overridden in the body, and the link is established in the
// same transaction.
//
// Body: { slotId, content, explanation?, correctAnswer?, rubric?,
//
//	points?, scoringMode?, wrongPenaltyPct?, options?,
//	questionType? (override; defaults to slot's), forceLink? }
