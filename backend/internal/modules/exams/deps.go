package exams

import (
	"database/sql"
	"log/slog"
	"net/http"
	"strings"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
)

type ExamAction = collabdomain.AccessAction
type ResourceAccess = collabdomain.ResourceAccess

const (
	ActionRead   = collabdomain.ActionRead
	ActionWrite  = collabdomain.ActionWrite
	ActionDelete = collabdomain.ActionDelete
)

type AuthContext struct {
	UserID string
	Roles  []string
}

type Deps struct {
	DB                     *sql.DB
	Logger                 *slog.Logger
	RequirePermission      func(http.ResponseWriter, *http.Request, string) bool
	RequireEffectiveTenant func(http.ResponseWriter, *http.Request) string
	RequireCSRF            func(http.ResponseWriter, *http.Request) bool
	RequireExamAccess      func(http.ResponseWriter, *http.Request, string, ExamAction) bool
	RequireSubjectAccess   func(http.ResponseWriter, *http.Request, string, AuthContext, string) bool
	RequireExamWriteAccess func(http.ResponseWriter, *http.Request, string, AuthContext, string) (string, bool)
	IsAdminOverrideRole    func(AuthContext) bool
	ValidateGradeLevel     func(*http.Request, string, string) map[string]string
	ExamAccessBatch        func(*http.Request, string, AuthContext, []string) map[string]ResourceAccess
	IsTenantAdmin          func(AuthContext) bool
	AuthFromContext        func(*http.Request) AuthContext
	ReadJSON               func(*http.Request, any) error
	Audit                  func(*http.Request, *string, string, string, string, string)
	WriteJSON              func(http.ResponseWriter, int, any)
	WriteError             func(http.ResponseWriter, int, string, string, *http.Request)
	WriteValidation        func(http.ResponseWriter, map[string]string, *http.Request)
}

type Handler struct{ deps Deps }

func NewHandler(deps Deps) *Handler { return &Handler{deps: deps} }
func (h *Handler) readJSON(r *http.Request, v any) error {
	return h.deps.ReadJSON(r, v)
}
func joinComma(parts []string) string { return strings.Join(parts, ", ") }

func ptrToString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
