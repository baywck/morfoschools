package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"

	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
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
	if examsmodule.QuestionContentExists(r.Context(), a.db, examID, contentHash) {
		writeValidationError(w, map[string]string{
			"content": "A question with the same text already exists in this exam",
		}, r)
		return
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

	id, err := examsmodule.InsertQuestion(r.Context(), tx, examsmodule.CreateQuestionRow{
		TenantID: tenantID, ExamID: examID, SectionID: ptrToString(req.SectionID), QuestionType: req.QuestionType,
		Content: req.Content, Explanation: req.Explanation, CorrectAnswer: req.CorrectAnswer, Rubric: string(req.Rubric),
		Points: points, SortOrder: sortOrder, ScoringMode: scoringMode, WrongPenaltyPct: req.WrongPenaltyPct,
		ShuffleOpts: req.ShuffleOpts, ContentHash: contentHash, ContentNorm: normalizeQuestionContent(req.Content),
		CreatedBy: auth.UserID, BlueprintSlotID: slotIDForInsert, StimulusID: ptrToString(req.StimulusID), GroupID: ptrToString(req.GroupID),
	})
	if err != nil {
		a.logger.Error("create question failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create question", r)
		return
	}

	// If forceLink was used on an existing slot, clear any other question
	// previously linked to it so the partial unique index stays satisfied.
	if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" && req.ForceLink {
		if err := examsmodule.ClearOtherQuestionSlotLinks(r.Context(), tx, *req.BlueprintSlotID, id); err != nil {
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
			if _, err := a.updateExamBlueprintSlot(r.Context(), tx, *req.BlueprintSlotID, inlinePatch); err != nil {
				writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not patch slot metadata", r)
				return
			}
		}
	}

	// Insert options in the same transaction so a failure rolls back the
	// question too. The trigger fn_exam_question_recount_correct will fire
	// per-row and update correct_count automatically.
	if err := examsmodule.InsertQuestionOptions(r.Context(), tx, tenantID, id, toOptionReplacements(req.Options)); err != nil {
		a.logger.Error("create option failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create option", r)
		return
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
	converted := make([]questionsdomain.PayloadOption, 0, len(options))
	for _, option := range options {
		converted = append(converted, questionsdomain.PayloadOption{IsCorrect: option.IsCorrect})
	}
	return questionsdomain.ValidatePayload(qType, content, scoringMode, converted)
}

// --- Update question ---

func (a *App) loadExamUsesKisiKisi(ctx context.Context, tenantID, examID string) (bool, error) {
	return examsmodule.LoadExamUsesKisiKisi(ctx, a.db, tenantID, examID)
}

// ensureExamBlueprint returns the exam's blueprint id, creating an
// ad-hoc one when missing. Runs inside the supplied transaction so the
// question insert and blueprint creation share a fate.

func (a *App) updateExamBlueprintSlot(ctx context.Context, tx *sql.Tx, slotID string, p slotPayload) (bool, error) {
	return blueprintsmodule.UpdateExamBlueprintSlot(ctx, tx, slotID, toDomainSlotPayload(p))
}

func (a *App) isTemplateSlotLocked(ctx context.Context, tenantID, slotID string) bool {
	locked, err := blueprintsmodule.IsTemplateSlotLocked(ctx, a.db, tenantID, slotID)
	return err == nil && locked
}

func (a *App) ensureExamBlueprint(ctx context.Context, tx *sql.Tx, tenantID, examID string) (string, error) {
	return blueprintsmodule.EnsureExamBlueprint(ctx, tx, tenantID, examID)
}

// appendBlueprintSlot inserts a new slot at the end of the blueprint
// and returns its id. Runs inside the supplied transaction.
func (a *App) appendBlueprintSlot(ctx context.Context, tx *sql.Tx, blueprintID string, p slotPayload) (string, error) {
	return blueprintsmodule.AppendExamBlueprintSlot(ctx, tx, blueprintID, toDomainSlotPayload(p))
}

// slotPayloadHasMeta reports whether the inline kisi-kisi fields on a
// slot payload are non-empty. Used to decide whether handleUpdate /
// handleCreate question handlers should write through to the slot.
func slotPayloadHasMeta(p slotPayload) bool {
	return blueprintsdomain.HasSlotMetadata(blueprintsdomain.SlotMetadata{
		CPElementID:         p.CPElementID,
		CapaianPembelajaran: p.CapaianPembelajaran,
		ElemenCP:            p.ElemenCP,
		TujuanPembelajaran:  p.TujuanPembelajaran,
		MateriPokok:         p.MateriPokok,
		Kelas:               p.Kelas,
		Semester:            p.Semester,
		IndikatorSoal:       p.IndikatorSoal,
		CognitiveLevel:      p.CognitiveLevel,
		Difficulty:          p.Difficulty,
	})
}

// validateStimulusForExam ensures the stimulus exists in the tenant
// and is reachable from this exam (lifecycle=shared OR exam_scoped
// belonging to this exam). Returns a fields map (empty when valid).

func (a *App) validateSectionForExam(ctx context.Context, tenantID, examID, sectionID string) map[string]string {
	return examsmodule.ValidateSectionForExam(ctx, a.db, tenantID, examID, sectionID)
}

func (a *App) questionContentDuplicateExists(ctx context.Context, tenantID, examID, contentHash, excludeQuestionID string) bool {
	return examsmodule.QuestionContentDuplicateExists(ctx, a.db, tenantID, examID, contentHash, excludeQuestionID)
}

func (a *App) validateStimulusForExam(ctx context.Context, tenantID, examID, stimulusID string) map[string]string {
	return examsmodule.ValidateStimulusForExam(ctx, a.db, tenantID, examID, stimulusID)
}

func (a *App) validateGroupForExam(ctx context.Context, tenantID, examID, groupID string) map[string]string {
	return examsmodule.ValidateGroupForExam(ctx, a.db, tenantID, examID, groupID)
}

func (a *App) validateSlotForExam(ctx context.Context, tenantID, examID, slotID string, forceLink bool, excludeQuestionID string) map[string]string {
	return examsmodule.ValidateSlotForExam(ctx, a.db, tenantID, examID, slotID, forceLink, excludeQuestionID)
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
