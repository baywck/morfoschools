package app

import (
	"context"
	"net/http"
	"strings"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

func (a *App) checkTeacherSubjectAccess(ctx context.Context, tenantID, userID, subjectID string) bool {
	return examsmodule.NewHandler(a.examModuleDeps()).CheckTeacherSubjectAccess(ctx, tenantID, userID, subjectID)
}

func (a *App) requireExamSubjectAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth *AuthContext, subjectID string,
) bool {
	return examsmodule.NewHandler(a.examModuleDeps()).RequireSubjectAccess(w, r, tenantID, toExamsAuth(auth), subjectID)
}

func (a *App) requireExamWriteAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth *AuthContext, examID string,
) (subjectID string, ok bool) {
	return examsmodule.NewHandler(a.examModuleDeps()).RequireExamWriteAccess(w, r, tenantID, toExamsAuth(auth), examID)
}

func (a *App) requireQuestionWriteAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth *AuthContext, questionID string,
) (examID string, ok bool) {
	return examsmodule.NewHandler(a.examModuleDeps()).RequireQuestionWriteAccess(w, r, tenantID, toExamsAuth(auth), questionID)
}

func (a *App) requireOptionWriteAccess(
	w http.ResponseWriter, r *http.Request,
	tenantID string, auth *AuthContext, optionID string,
) (questionID string, ok bool) {
	return examsmodule.NewHandler(a.examModuleDeps()).RequireOptionWriteAccess(w, r, tenantID, toExamsAuth(auth), optionID)
}

func toExamsAuth(auth *AuthContext) examsmodule.AuthContext {
	if auth == nil {
		return examsmodule.AuthContext{}
	}
	return examsmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}
}

func joinComma(parts []string) string { return strings.Join(parts, ", ") }
