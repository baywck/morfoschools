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
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

// From exams_access_helpers.go

func toExamsAuth(auth *AuthContext) examsmodule.AuthContext {
	if auth == nil {
		return examsmodule.AuthContext{}
	}
	return examsmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}
}

func hashContentValue(content *string) string {
	if content == nil {
		return ""
	}
	return questionsdomain.HashContent(*content)
}

func normalizeQuestionContentValue(content *string) string {
	if content == nil {
		return ""
	}
	return questionsdomain.NormalizeQuestionContent(*content)
}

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
	examID, ok := examsmodule.NewHandler(a.examModuleDeps()).RequireQuestionWriteAccess(w, r, tenantID, toExamsAuth(auth), qid)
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
		ContentHash:     hashContentValue(req.Content),
		ContentNorm:     normalizeQuestionContentValue(req.Content),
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
