package courses

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
)

type AuthContext struct {
	UserID string
}

type Deps struct {
	DB                     *sql.DB
	Logger                 *slog.Logger
	RequirePermission      func(http.ResponseWriter, *http.Request, string) bool
	RequireEffectiveTenant func(http.ResponseWriter, *http.Request) string
	RequireCSRF            func(http.ResponseWriter, *http.Request) bool
	RequireCourseAccess    func(http.ResponseWriter, *http.Request, string, collabdomain.AccessAction) bool
	AuthFromContext        func(r *http.Request) AuthContext
	Audit                  func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string)
	WriteJSON              func(http.ResponseWriter, int, any)
	WriteError             func(http.ResponseWriter, int, string, string, *http.Request)
	WriteValidation        func(http.ResponseWriter, map[string]string, *http.Request)
	// ValidateGradeLevel checks the grade against the tenant education
	// profile. Grade is optional metadata, so an empty grade (or a nil func)
	// skips validation entirely.
	ValidateGradeLevel func(ctx context.Context, tenantID, gradeLevel string) map[string]string
	UploadObject       func(ctx context.Context, key, contentType, cacheControl string, body io.Reader) (string, error)
	// AssetsBaseURL is the public R2 base; only files under it are proxied
	// to students by the in-portal document reader.
	AssetsBaseURL string
}

type Handler struct {
	deps          Deps
	courseService *CourseService
}

func NewHandler(deps Deps) *Handler {
	return &Handler{
		deps:          deps,
		courseService: NewCourseService(NewCourseRepository(deps.DB)),
	}
}
