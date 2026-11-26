package programs

import (
	"context"
	"database/sql"
	"log/slog"
	"net/http"
)

type AuthContext struct {
	UserID       string
	ProgramAdmin bool
}

type Deps struct {
	DB                     *sql.DB
	Logger                 *slog.Logger
	RequirePermission      func(http.ResponseWriter, *http.Request, string) bool
	RequireEffectiveTenant func(http.ResponseWriter, *http.Request) string
	RequireCSRF            func(http.ResponseWriter, *http.Request) bool
	AuthFromContext        func(r *http.Request) AuthContext
	Audit                  func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string)
	WriteJSON              func(http.ResponseWriter, int, any)
	WriteError             func(http.ResponseWriter, int, string, string, *http.Request)
	WriteValidation        func(http.ResponseWriter, map[string]string, *http.Request)
	// ValidateGradeLevel checks the grade against the tenant education
	// profile — grade is never free-typed, same contract as exams/classes.
	ValidateGradeLevel func(ctx context.Context, tenantID, gradeLevel string) map[string]string
}

type Handler struct {
	deps           Deps
	programService *ProgramService
}

func NewHandler(deps Deps) *Handler {
	return &Handler{
		deps:           deps,
		programService: NewProgramService(NewProgramRepository(deps.DB)),
	}
}
