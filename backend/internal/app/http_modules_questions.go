package app

import (
	"context"
	"database/sql"
	"encoding/json"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
	"morfoschools/backend/internal/platform/textutil"
	"net/http"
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
		SectionID       *string                      `json:"sectionId"`
		GroupID         *string                      `json:"groupId"`
		StimulusID      *string                      `json:"stimulusId"`
		QuestionType    string                       `json:"questionType"`
		Content         string                       `json:"content"`
		Explanation     string                       `json:"explanation"`
		CorrectAnswer   string                       `json:"correctAnswer"`
		Rubric          json.RawMessage              `json:"rubric"`
		Points          *float64                     `json:"points"`
		SortOrder       *int                         `json:"sortOrder"`
		ScoringMode     string                       `json:"scoringMode"`
		WrongPenaltyPct *float64                     `json:"wrongPenaltyPct"`
		ShuffleOpts     *bool                        `json:"shuffleOptionsOverride"`
		BlueprintSlotID *string                      `json:"blueprintSlotId"`
		ForceLink       bool                         `json:"forceLink"`
		Options         []examsmodule.QuestionOption `json:"options"`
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

	if errs := examsmodule.ValidateQuestionPayload(req.QuestionType, req.Content, req.ScoringMode, req.Options); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(slotPayload{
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
	})); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	// Section is mandatory (Phase 9.8). Fall back to the exam's first
	// section when the client does not specify one — belt-and-suspenders
	// for older clients that haven't migrated to the new canvas.
	if req.SectionID == nil || *req.SectionID == "" {
		fallback, err := examsmodule.FirstSectionID(r.Context(), a.db, tenantID, examID)
		if err != nil {
			writeValidationError(w, map[string]string{
				"sectionId": "Exam has no sections; create one before adding questions",
			}, r)
			return
		}
		req.SectionID = &fallback
	}
	// Validate the section actually belongs to this exam (and tenant).
	if errs := examsmodule.ValidateSectionForExam(r.Context(), a.db, tenantID, examID, *req.SectionID); len(errs) > 0 {
		writeValidationError(w, errs, r)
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
		if errs := examsmodule.ValidateStimulusForExam(r.Context(), a.db, tenantID, examID, *req.StimulusID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}
	if hasGroup {
		if errs := examsmodule.ValidateGroupForExam(r.Context(), a.db, tenantID, examID, *req.GroupID); len(errs) > 0 {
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
	usesKisiKisi, err := examsmodule.LoadExamUsesKisiKisi(r.Context(), a.db, tenantID, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "exam_lookup_failed", "Could not load exam state", r)
		return
	}
	if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
		if errs := examsmodule.ValidateSlotForExam(r.Context(), a.db, tenantID, examID, *req.BlueprintSlotID, req.ForceLink, ""); len(errs) > 0 {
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
		sortOrder = examsmodule.ResolveQuestionPosition(
			r.Context(), a.db,
			examID,
			textutil.StringValue(req.SectionID),
			textutil.StringValue(req.GroupID),
		)
	}
	contentHash := questionsdomain.HashContent(req.Content)

	// Block duplicate question content within the same exam (committed rows).
	if examsmodule.QuestionContentExists(r.Context(), a.db, examID, contentHash) {
		writeValidationError(w, map[string]string{
			"content": "A question with the same text already exists in this exam",
		}, r)
		return
	}

	result, err := examsmodule.ExecuteCreateQuestionTransaction(r.Context(), a.db, func(tx *sql.Tx) (examsmodule.CreateQuestionTxResult, error) {
		// Auto-blueprint + auto-slot path (Phase 9.8). When the exam tracks
		// kisi-kisi but the request does not point at an existing slot, we
		// ensure a blueprint exists and append a new slot carrying the
		// inline metadata fields. The newly-minted slot id is then used as
		// the question's binding.
		slotIDForInsert := ""
		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
			slotIDForInsert = *req.BlueprintSlotID
		} else if usesKisiKisi {
			blueprintID, berr := blueprintsmodule.EnsureExamBlueprint(r.Context(), tx, tenantID, examID)
			if berr != nil {
				return examsmodule.CreateQuestionTxResult{}, berr
			}
			newSlotID, serr := blueprintsmodule.AppendExamBlueprintSlot(r.Context(), tx, blueprintID, toDomainSlotPayload(slotPayload{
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
			}))
			if serr != nil {
				return examsmodule.CreateQuestionTxResult{}, serr
			}
			slotIDForInsert = newSlotID
		}

		id, err := examsmodule.InsertQuestion(r.Context(), tx, examsmodule.CreateQuestionRow{
			TenantID: tenantID, ExamID: examID, SectionID: textutil.StringValue(req.SectionID), QuestionType: req.QuestionType,
			Content: req.Content, Explanation: req.Explanation, CorrectAnswer: req.CorrectAnswer, Rubric: string(req.Rubric),
			Points: points, SortOrder: sortOrder, ScoringMode: scoringMode, WrongPenaltyPct: req.WrongPenaltyPct,
			ShuffleOpts: req.ShuffleOpts, ContentHash: contentHash, ContentNorm: questionsdomain.NormalizeQuestionContent(req.Content),
			CreatedBy: auth.UserID, BlueprintSlotID: slotIDForInsert, StimulusID: textutil.StringValue(req.StimulusID), GroupID: textutil.StringValue(req.GroupID),
		})
		if err != nil {
			return examsmodule.CreateQuestionTxResult{}, err
		}

		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" && req.ForceLink {
			if err := examsmodule.ClearOtherQuestionSlotLinks(r.Context(), tx, *req.BlueprintSlotID, id); err != nil {
				return examsmodule.CreateQuestionTxResult{}, err
			}
		}

		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
			inlinePatch := slotPayload{CPElementID: req.CPElementID, CapaianPembelajaran: req.CapaianPembelajaran, ElemenCP: req.ElemenCP, TujuanPembelajaran: req.TujuanPembelajaran, MateriPokok: req.MateriPokok, Kelas: req.Kelas, Semester: req.Semester, IndikatorSoal: req.IndikatorSoal, CognitiveLevel: req.CognitiveLevel, Difficulty: req.Difficulty}
			if blueprintsdomain.HasSlotPayloadMetadata(toDomainSlotPayload(inlinePatch)) {
				if _, err := blueprintsmodule.UpdateExamBlueprintSlot(r.Context(), tx, *req.BlueprintSlotID, toDomainSlotPayload(inlinePatch)); err != nil {
					return examsmodule.CreateQuestionTxResult{}, err
				}
			}
		}

		if err := examsmodule.InsertQuestionOptions(r.Context(), tx, tenantID, id, examsmodule.OptionReplacementsFromQuestionOptions(req.Options)); err != nil {
			return examsmodule.CreateQuestionTxResult{}, err
		}
		return examsmodule.CreateQuestionTxResult{QuestionID: id, SlotID: slotIDForInsert}, nil
	})
	if err != nil {
		a.logger.Error("create question failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create question", r)
		return
	}
	id := result.QuestionID
	slotIDForInsert := result.SlotID

	a.audit(r.Context(), &tenantID, auth.UserID, "questions.create", "exam_question", id, r)
	resp := map[string]any{"id": id}
	if slotIDForInsert != "" {
		resp["slotId"] = slotIDForInsert
		a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.slot_filled", "exam_blueprint_slot", slotIDForInsert, r)
	}
	writeJSON(w, http.StatusCreated, resp)
}

// --- Update question ---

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

// From exams_access_helpers.go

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
	moduleAuth := examsmodule.AuthContext{}
	if auth != nil {
		moduleAuth = examsmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}
	}
	examID, ok := examsmodule.NewHandler(a.examModuleDeps()).RequireQuestionWriteAccess(w, r, tenantID, moduleAuth, qid)
	if !ok {
		return
	}

	var req struct {
		SectionID       *string                       `json:"sectionId"`
		GroupID         *string                       `json:"groupId"`
		StimulusID      *string                       `json:"stimulusId"`
		QuestionType    *string                       `json:"questionType"`
		Content         *string                       `json:"content"`
		Explanation     *string                       `json:"explanation"`
		CorrectAnswer   *string                       `json:"correctAnswer"`
		Rubric          *json.RawMessage              `json:"rubric"`
		Points          *float64                      `json:"points"`
		SortOrder       *int                          `json:"sortOrder"`
		ScoringMode     *string                       `json:"scoringMode"`
		WrongPenaltyPct *float64                      `json:"wrongPenaltyPct"`
		ShuffleOpts     *bool                         `json:"shuffleOptionsOverride"`
		BlueprintSlotID *string                       `json:"blueprintSlotId"`
		ForceLink       bool                          `json:"forceLink"`
		Options         *[]examsmodule.QuestionOption `json:"options"`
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
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(slotPayload{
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
	})); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	// Kisi-kisi axis (ADR-0012). When uses_kisi_kisi=true the caller
	// cannot null out blueprint_slot_id without first toggling kisi-kisi
	// off. New slot bindings must validate against the exam's blueprint.
	usesKisiKisi, err := examsmodule.LoadExamUsesKisiKisi(r.Context(), a.db, tenantID, examID)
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
			if errs := examsmodule.ValidateSlotForExam(r.Context(), a.db, tenantID, examID, *req.BlueprintSlotID, req.ForceLink, qid); len(errs) > 0 {
				writeValidationError(w, errs, r)
				return
			}
		}
	}

	// Stimulus axis (ADR-0012) — mutex on update too. We compute the
	// post-state using current row values when the patch omits a field.
	stimGroupState, err := examsmodule.LoadQuestionStimulusGroup(r.Context(), a.db, tenantID, qid)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	effStimulus := ""
	if stimGroupState.StimulusID.Valid {
		effStimulus = stimGroupState.StimulusID.String
	}
	if req.StimulusID != nil {
		effStimulus = *req.StimulusID
	}
	effGroup := ""
	if stimGroupState.GroupID.Valid {
		effGroup = stimGroupState.GroupID.String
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
		if errs := examsmodule.ValidateStimulusForExam(r.Context(), a.db, tenantID, examID, *req.StimulusID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}
	if req.GroupID != nil && *req.GroupID != "" {
		if errs := examsmodule.ValidateGroupForExam(r.Context(), a.db, tenantID, examID, *req.GroupID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// Load current question type + content for post-state validation and
	// duplicate-on-update checks.
	questionState, err := examsmodule.LoadQuestionState(r.Context(), a.db, tenantID, qid)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	curType, curContent, curScoringMode := questionState.Type, questionState.Content, questionState.ScoringMode

	// Validate optional section reassignment belongs to the same exam/tenant
	// (unless cleared). Without this check, a malicious caller can move a
	// question into an unrelated section by guessing UUIDs.
	if req.SectionID != nil && *req.SectionID != "" {
		if errs := examsmodule.ValidateSectionForExam(r.Context(), a.db, tenantID, examID, *req.SectionID); len(errs) > 0 {
			writeValidationError(w, errs, r)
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
		slotID, _ := examsmodule.LoadQuestionSlotID(r.Context(), a.db, tenantID, qid)
		locked, lockErr := blueprintsmodule.IsTemplateSlotLocked(r.Context(), a.db, tenantID, slotID.String)
		if slotID.Valid && slotID.String != "" && lockErr == nil && locked && *req.QuestionType != curType {
			writeValidationError(w, map[string]string{
				"questionType": "Type is locked from template; unlink the slot first",
			}, r)
			return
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
		if errs := examsmodule.ValidateQuestionPayload(effectiveType, effectiveContent, effectiveScoringMode, *req.Options); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	} else if req.Content != nil || req.ScoringMode != nil || req.QuestionType != nil {
		// No new options supplied. Validate against existing options so a
		// content/scoringMode/questionType patch alone cannot break invariants.
		existingOptions := examsmodule.NewHandler(a.examModuleDeps()).LoadOptions(r, qid)
		if errs := examsmodule.ValidateQuestionPayload(effectiveType, effectiveContent, effectiveScoringMode, existingOptions); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// Duplicate-on-update: if content is changing, ensure no other question
	// in this exam has the same content_hash.
	if req.Content != nil {
		newHash := questionsdomain.HashContent(*req.Content)
		if examsmodule.QuestionContentDuplicateExists(r.Context(), a.db, tenantID, examID, newHash, qid) {
			writeValidationError(w, map[string]string{
				"content": "Another question with the same text already exists in this exam",
			}, r)
			return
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

	q, args := examsmodule.BuildQuestionUpdateSQL(qid, tenantID, examsmodule.QuestionUpdatePatch{
		SectionID:       req.SectionID,
		GroupID:         req.GroupID,
		StimulusID:      req.StimulusID,
		QuestionType:    req.QuestionType,
		EffectiveType:   effectiveType,
		CurrentType:     curType,
		Content:         req.Content,
		ContentHash:     questionsdomain.HashContentValue(req.Content),
		ContentNorm:     questionsdomain.NormalizeQuestionContentValue(req.Content),
		Explanation:     req.Explanation,
		CorrectAnswer:   req.CorrectAnswer,
		Rubric:          req.Rubric,
		Points:          req.Points,
		SortOrder:       req.SortOrder,
		ScoringMode:     req.ScoringMode,
		WrongPenaltyPct: req.WrongPenaltyPct,
		ShuffleOpts:     req.ShuffleOpts,
		BlueprintSlotID: req.BlueprintSlotID,
	})

	if len(args) == 0 && req.Options == nil && req.SectionID == nil && req.BlueprintSlotID == nil && req.StimulusID == nil && req.GroupID == nil &&
		req.CPElementID == nil && req.CapaianPembelajaran == nil && req.ElemenCP == nil && req.TujuanPembelajaran == nil &&
		req.MateriPokok == nil && req.Kelas == nil && req.Semester == nil && req.IndikatorSoal == nil &&
		req.CognitiveLevel == nil && req.Difficulty == nil {
		writeJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "no_change"})
		return
	}

	txResult, err := examsmodule.ExecuteUpdateQuestionTransaction(r.Context(), a.db, func(tx *sql.Tx) (examsmodule.UpdateQuestionTxResult, error) {
		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" && req.ForceLink {
			if err := examsmodule.ClearOtherQuestionSlotLinks(r.Context(), tx, *req.BlueprintSlotID, qid); err != nil {
				return examsmodule.UpdateQuestionTxResult{}, err
			}
		}
		if err := examsmodule.ExecuteQuestionUpdate(r.Context(), tx, q, args...); err != nil {
			return examsmodule.UpdateQuestionTxResult{}, err
		}
		if req.Options != nil {
			if err := examsmodule.ReplaceQuestionOptions(r.Context(), tx, tenantID, qid, examsmodule.OptionReplacementsFromQuestionOptions(*req.Options)); err != nil {
				return examsmodule.UpdateQuestionTxResult{}, err
			}
		}
		slotPatch := slotPayload{CPElementID: req.CPElementID, CapaianPembelajaran: req.CapaianPembelajaran, ElemenCP: req.ElemenCP, TujuanPembelajaran: req.TujuanPembelajaran, MateriPokok: req.MateriPokok, Kelas: req.Kelas, Semester: req.Semester, IndikatorSoal: req.IndikatorSoal, CognitiveLevel: req.CognitiveLevel, Difficulty: req.Difficulty}
		if blueprintsdomain.HasSlotPayloadMetadata(toDomainSlotPayload(slotPatch)) {
			effectiveSlotID := examsmodule.ResolveQuestionSlotID(r.Context(), tx, tenantID, qid, req.BlueprintSlotID)
			if effectiveSlotID != "" {
				updated, err := blueprintsmodule.UpdateExamBlueprintSlot(r.Context(), tx, effectiveSlotID, toDomainSlotPayload(slotPatch))
				if err != nil {
					return examsmodule.UpdateQuestionTxResult{}, err
				}
				return examsmodule.UpdateQuestionTxResult{SlotID: effectiveSlotID, SlotUpdated: updated}, nil
			}
		}
		return examsmodule.UpdateQuestionTxResult{}, nil
	})
	if err != nil {
		a.logger.Error("update question failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update question", r)
		return
	}
	if txResult.SlotUpdated {
		a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.slot_updated", "exam_blueprint_slot", txResult.SlotID, r)
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "questions.update", "exam_question", qid, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "updated"})
}

// --- Delete question ---

// From blueprint_slots_create_types.go

type agentCreateBlueprintSlotsArgs = blueprintsmodule.AgentCreateBlueprintSlotsArgs

// From blueprint_slot_edit_types.go

type agentEditBlueprintSlotArgs struct {
	SlotID      string      `json:"slotId"`
	Instruction string      `json:"instruction,omitempty"`
	Before      slotPayload `json:"before"`
	After       slotPayload `json:"after"`
}

type blueprintSlotAIEditResponse struct {
	ProposalID string                      `json:"proposalId"`
	Workflow   orchestrator.Workflow       `json:"workflow"`
	Before     slotPayload                 `json:"before"`
	After      slotPayload                 `json:"after"`
	Diff       []orchestrator.SlotEditDiff `json:"diff"`
	Warnings   []string                    `json:"warnings,omitempty"`
	Preview    string                      `json:"preview"`
}

// Blueprint slots — the structural definition of an assessment unit.
// Per ADR-0010, slots exist in two parallel tables:
//
//   blueprint_template_slots — owned by a blueprint_template (library)
//   exam_blueprint_slots     — cloned snapshot owned by exam_blueprints
//
// Mutation patterns differ:
//   - Template slots are edited in the library before any clone
//   - Exam slots can be edited only while the exam_blueprint is 'draft'
//     (locked once the parent exam is published)
//
// Both share the same field shape (competency, level, difficulty, type,
// points, AKM dimensions, optional stimulus_id), so we share validation
// and SET-clause assembly. The parent table is supplied at the handler
// boundary.
