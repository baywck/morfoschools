package app

import (
	"context"
	"net/http"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	examsmodule "morfoschools/backend/internal/modules/exams"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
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
			return tenancymodule.ValidateTenantGradeLevel(r.Context(), func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, gradeLevel)
		},
		ValidateGroupForExam: func(ctx context.Context, tenantID, examID, groupID string) map[string]string {
			return examsmodule.ValidateGroupForExam(ctx, a.db, tenantID, examID, groupID)
		},
		ValidateStimulusForExam: func(ctx context.Context, tenantID, examID, stimulusID string) map[string]string {
			return examsmodule.ValidateStimulusForExam(ctx, a.db, tenantID, examID, stimulusID)
		},
		ValidateSlotForExam: func(ctx context.Context, tenantID, examID, slotID string, forceLink bool, excludeQuestionID string) map[string]string {
			return examsmodule.ValidateSlotForExam(ctx, a.db, tenantID, examID, slotID, forceLink, excludeQuestionID)
		},
		HashContent:              hashContent,
		NormalizeQuestionContent: questionsdomain.NormalizeQuestionContent,
		NextSectionPosition:      examsmodule.NextSectionPosition,
		IsAdminOverrideRole: func(auth examsmodule.AuthContext) bool {
			return collabdomain.IsAdminOverrideRole(false, auth.Roles)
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

// From exam_sections_routes.go
func (a *App) registerExamSectionRoutes(mux *http.ServeMux) {
	examsmodule.NewHandler(examsmodule.Deps{
		DB: a.db, Logger: a.logger,
		RequirePermission: a.RequirePermission, RequireEffectiveTenant: a.RequireEffectiveTenant, RequireCSRF: a.RequireCSRF,
		RequireExamAccess: func(w http.ResponseWriter, r *http.Request, examID string, action examsmodule.ExamAction) bool {
			return a.requireExamAccess(w, r, examID, action)
		},
		AuthFromContext: func(r *http.Request) examsmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return examsmodule.AuthContext{}
			}
			return examsmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
	}).RegisterExamSectionRoutes(mux)
}

// From stimuli_routes.go
func (a *App) registerStimuliRoutes(mux *http.ServeMux) {
	examsmodule.NewHandler(a.examModuleDeps()).RegisterStimuliRoutes(mux)
}

// From exam_curriculum_context.go
func (a *App) registerExamCurriculumContextRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/exams/{id}/curriculum-context", a.handleGetExamCurriculumContext)
}

func (a *App) handleGetExamCurriculumContext(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	resp, err := a.ensureExamCurriculumContext(r.Context(), tenantID, examID)
	if err != nil {
		a.logger.Error("ensure exam curriculum context failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, examsmodule.CurriculumContextErrorCode(), examsmodule.CurriculumContextErrorMessage(), r)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) ensureExamCurriculumContext(ctx context.Context, tenantID, examID string) (examsmodule.CurriculumContextResponse, error) {
	return examsmodule.EnsureCurriculumContextWithClient(ctx, a.db, a.db, http.DefaultClient, tenantID, examID)
}
