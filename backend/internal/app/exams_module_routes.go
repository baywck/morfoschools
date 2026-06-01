package app

import (
	"context"
	"net/http"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

func (a *App) examModuleDeps() examsmodule.Deps {
	return examsmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		RequireExamAccess: func(w http.ResponseWriter, r *http.Request, examID string, action examsmodule.ExamAction) bool {
			return a.requireExamAccess(w, r, examID, action)
		},
		ValidateGradeLevel: func(r *http.Request, tenantID string, gradeLevel string) map[string]string {
			return a.validateTenantGradeLevel(r.Context(), tenantID, gradeLevel)
		},
		ValidateGroupForExam:    a.validateGroupForExam,
		ValidateStimulusForExam: a.validateStimulusForExam,
		ValidateQuestionPayload: func(qType, content, scoringMode string, options []examsmodule.QuestionOption) map[string]string {
			converted := make([]questionOption, 0, len(options))
			for _, option := range options {
				converted = append(converted, questionOption(option))
			}
			return validateQuestionPayload(qType, content, scoringMode, converted)
		},
		ValidateSlotForExam:      a.validateSlotForExam,
		HashContent:              hashContent,
		NormalizeQuestionContent: normalizeQuestionContent,
		NextSectionPosition: func(ctx context.Context, db examsmodule.Queryer, sectionID string) int {
			return nextSectionPosition(ctx, a.db, sectionID)
		},
		IsAdminOverrideRole: func(auth examsmodule.AuthContext) bool {
			return isAdminOverrideRole(&AuthContext{UserID: auth.UserID, Roles: auth.Roles})
		},
		AuthFromContext: func(r *http.Request) examsmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return examsmodule.AuthContext{}
			}
			return examsmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}
		},
		ReadJSON: readJSON,
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
	}
}
