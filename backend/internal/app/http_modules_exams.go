package app

import (
	"context"
	"io"
	collabdomain "morfoschools/backend/internal/domain/collaboration"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	"morfoschools/backend/internal/platform/storage"
	examsmodule "morfoschools/backend/internal/modules/exams"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
	"net/http"
)

func (a *App) registerExamRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/exams", a.handleListExams)
	mux.HandleFunc("POST /api/v1/exams", a.handleCreateExam)
	mux.HandleFunc("GET /api/v1/exams/{id}", a.handleGetExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}", a.handleUpdateExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/publish", a.handlePublishExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/unpublish", a.handleUnpublishExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/archive", a.handleArchiveExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/restore", a.handleRestoreExam)
	mux.HandleFunc("DELETE /api/v1/exams/{id}", a.handleHardDeleteExam)
	mux.HandleFunc("POST /api/v1/exams/{id}/images", a.handleUploadExamImage)
	mux.HandleFunc("GET /api/v1/exams/{id}/proctors", a.handleListProctors)
	mux.HandleFunc("POST /api/v1/exams/{id}/proctors", a.handleAssignProctor)
	mux.HandleFunc("DELETE /api/v1/exam-proctors/{proctorId}", a.handleRemoveProctor)
	mux.HandleFunc("GET /api/v1/exams/{id}/attempts", a.handleMonitorAttempts)
	mux.HandleFunc("POST /api/v1/exam-attempts/{attemptId}/unlock", a.handleUnlockAttempt)
	mux.HandleFunc("GET /api/v1/exam-attempts/{attemptId}/events", a.handleAttemptIntegrityLog)
	mux.HandleFunc("GET /api/v1/exam-attempts/{attemptId}", a.handleGetAttemptForGrading)
	mux.HandleFunc("PUT /api/v1/exam-attempts/{attemptId}/grades", a.handleSaveGrades)
}

func (a *App) handleUploadExamImage(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUploadImage(w, r)
}

func (a *App) handleMonitorAttempts(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleMonitorAttempts(w, r)
}

func (a *App) handleUnlockAttempt(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUnlockAttempt(w, r)
}

func (a *App) handleAttemptIntegrityLog(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleAttemptIntegrityLog(w, r)
}

func (a *App) handleGetAttemptForGrading(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetAttemptForGrading(w, r)
}

func (a *App) handleSaveGrades(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleSaveGrades(w, r)
}

// registerStudentExamRoutes exposes the /my/* surface a student uses to sit
// an exam. Gated by exams:take, which only the student role holds.
func (a *App) registerStudentExamRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/my/exams", a.handleMyExams)
	mux.HandleFunc("GET /api/v1/my/exams/{id}", a.handleMyExamLobby)
	mux.HandleFunc("POST /api/v1/my/exams/{id}/attempts", a.handleStartAttempt)
	mux.HandleFunc("GET /api/v1/my/attempts/{attemptId}", a.handleGetAttempt)
	mux.HandleFunc("PUT /api/v1/my/attempts/{attemptId}/responses", a.handleSaveResponses)
	mux.HandleFunc("POST /api/v1/my/attempts/{attemptId}/events", a.handleReportEvents)
	mux.HandleFunc("POST /api/v1/my/attempts/{attemptId}/statement", a.handleSubmitStatement)
	mux.HandleFunc("POST /api/v1/my/attempts/{attemptId}/submit", a.handleSubmitAttempt)
}

func (a *App) handleMyExams(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleMyExams(w, r)
}

func (a *App) handleMyExamLobby(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleMyExamLobby(w, r)
}

func (a *App) handleStartAttempt(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleStartAttempt(w, r)
}

func (a *App) handleGetAttempt(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetAttempt(w, r)
}

func (a *App) handleSaveResponses(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleSaveResponses(w, r)
}

func (a *App) handleReportEvents(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleReportEvents(w, r)
}

func (a *App) handleSubmitStatement(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleSubmitStatement(w, r)
}

func (a *App) handleSubmitAttempt(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleSubmitAttempt(w, r)
}

func (a *App) handleListProctors(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListProctors(w, r)
}

func (a *App) handleAssignProctor(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleAssignProctor(w, r)
}

func (a *App) handleRemoveProctor(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleRemoveProctor(w, r)
}

func (a *App) handleCreateExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateExam(w, r)
}

func (a *App) handleListExams(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListExams(w, r)
}

func (a *App) handleGetExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetExam(w, r)
}

func (a *App) handleUpdateExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateExam(w, r)
}

func (a *App) handlePublishExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandlePublishExam(w, r)
}

func (a *App) handleUnpublishExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUnpublishExam(w, r)
}

func (a *App) handleArchiveExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleArchiveExam(w, r)
}

func (a *App) handleHardDeleteExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleHardDeleteExam(w, r)
}

func (a *App) handleRestoreExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleRestoreExam(w, r)
}

func (a *App) registerExamQuestionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/exams/{id}/questions", a.handleListQuestions)
	mux.HandleFunc("POST /api/v1/exams/{id}/questions", a.handleCreateQuestion)
	mux.HandleFunc("GET /api/v1/questions/{questionId}", a.handleGetQuestion)
	mux.HandleFunc("PATCH /api/v1/questions/{questionId}", a.handleUpdateQuestion)
	mux.HandleFunc("DELETE /api/v1/questions/{questionId}", a.handleDeleteQuestion)
	mux.HandleFunc("POST /api/v1/questions/{questionId}/options", a.handleCreateOption)
	mux.HandleFunc("PATCH /api/v1/options/{optionId}", a.handleUpdateOption)
	mux.HandleFunc("DELETE /api/v1/options/{optionId}", a.handleDeleteOption)
}

// --- List ---

// From questions_read_handlers.go
func (a *App) handleListQuestions(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListQuestions(w, r)
}

func (a *App) handleGetQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetQuestion(w, r)
}

// From questions_delete_handler.go
func (a *App) handleDeleteQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteQuestion(w, r)
}

// --- Options CRUD ---

// From question_options_handlers.go
func (a *App) handleCreateOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateOption(w, r)
}

func (a *App) handleUpdateOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateOption(w, r)
}

func (a *App) handleDeleteOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteOption(w, r)
}

// From question_moves.go
func (a *App) registerQuestionMoveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/exams/{id}/questions/move", a.handleMoveQuestion)
	mux.HandleFunc("GET /api/v1/exams/{id}/groups", a.handleListExamGroups)
	mux.HandleFunc("POST /api/v1/exams/{id}/groups", a.handleCreateQuestionGroup)
	mux.HandleFunc("PATCH /api/v1/groups/{groupId}", a.handleUpdateQuestionGroup)
	mux.HandleFunc("DELETE /api/v1/groups/{groupId}", a.handleDeleteQuestionGroup)
}

func (a *App) handleListExamGroups(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListExamGroups(w, r)
}

func (a *App) handleMoveQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleMoveQuestion(w, r)
}

func (a *App) handleCreateQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateQuestionGroup(w, r)
}

func (a *App) handleUpdateQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateQuestionGroup(w, r)
}

func (a *App) handleDeleteQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteQuestionGroup(w, r)
}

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
		HashContent:              questionsdomain.HashContent,
		NormalizeQuestionContent: questionsdomain.NormalizeQuestionContent,
		NextSectionPosition:      examsmodule.NextSectionPosition,
		IsAdminOverrideRole: func(auth examsmodule.AuthContext) bool {
			return collabdomain.IsAdminOverrideRole(false, auth.Roles)
		},
		IsTenantAdmin: func(auth examsmodule.AuthContext) bool {
			return collabdomain.IsTenantAdmin(auth.Roles)
		},
		ExamAccessBatch: func(r *http.Request, tenantID string, auth examsmodule.AuthContext, examIDs []string) map[string]examsmodule.ResourceAccess {
			return a.examAccessBatch(r.Context(), tenantID, &AuthContext{UserID: auth.UserID, Roles: auth.Roles}, examIDs)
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
		UploadObject: func(ctx context.Context, key, contentType, cacheControl string, body io.Reader) (string, error) {
			return storage.UploadToR2(ctx, storage.R2Config{
				Endpoint: a.cfg.R2Endpoint, AccessKey: a.cfg.R2AccessKey,
				SecretKey: a.cfg.R2SecretKey, Bucket: a.cfg.R2Bucket,
				PublicURL: a.cfg.R2PublicURL,
			}, key, contentType, cacheControl, body)
		},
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
