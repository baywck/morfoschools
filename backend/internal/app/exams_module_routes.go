package app

import (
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
		RequireSubjectAccess: func(w http.ResponseWriter, r *http.Request, tenantID string, auth examsmodule.AuthContext, subjectID string) bool {
			return a.requireExamSubjectAccess(w, r, tenantID, &AuthContext{UserID: auth.UserID, Roles: auth.Roles}, subjectID)
		},
		RequireExamWriteAccess: func(w http.ResponseWriter, r *http.Request, tenantID string, auth examsmodule.AuthContext, examID string) (string, bool) {
			return a.requireExamWriteAccess(w, r, tenantID, &AuthContext{UserID: auth.UserID, Roles: auth.Roles}, examID)
		},
		ExamAccessBatch: func(r *http.Request, tenantID string, auth examsmodule.AuthContext, ids []string) map[string]examsmodule.ResourceAccess {
			return a.examAccessBatch(r.Context(), tenantID, &AuthContext{UserID: auth.UserID, Roles: auth.Roles}, ids)
		},
		IsTenantAdmin: func(auth examsmodule.AuthContext) bool {
			return isTenantAdmin(&AuthContext{UserID: auth.UserID, Roles: auth.Roles})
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
