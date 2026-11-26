package exams

import (
	"context"
	"database/sql"
	"io"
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

type QuestionOption struct {
	ID           string   `json:"id"`
	Content      string   `json:"content"`
	IsCorrect    bool     `json:"isCorrect"`
	SortOrder    int      `json:"sortOrder"`
	PointsWeight *float64 `json:"pointsWeight,omitempty"`
}

type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

type Transactioner interface {
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

type TransactionQueryExecer interface {
	QueryExecer
	Transactioner
}

type DBTX interface {
	Queryer
	Execer
}

type QueryExecer interface {
	Queryer
	Execer
}

type AuthContext struct {
	UserID string
	Roles  []string
}

type Deps struct {
	DB                       *sql.DB
	Logger                   *slog.Logger
	RequirePermission        func(http.ResponseWriter, *http.Request, string) bool
	RequireEffectiveTenant   func(http.ResponseWriter, *http.Request) string
	RequireCSRF              func(http.ResponseWriter, *http.Request) bool
	RequireExamAccess        func(http.ResponseWriter, *http.Request, string, ExamAction) bool
	IsAdminOverrideRole      func(AuthContext) bool
	ValidateGradeLevel       func(*http.Request, string, string) map[string]string
	ValidateGroupForExam     func(context.Context, string, string, string) map[string]string
	ValidateStimulusForExam  func(context.Context, string, string, string) map[string]string
	HashContent              func(string) string
	NormalizeQuestionContent func(string) string
	NextSectionPosition      func(context.Context, Queryer, string) int
	ExamAccessBatch          func(*http.Request, string, AuthContext, []string) map[string]ResourceAccess
	IsTenantAdmin            func(AuthContext) bool
	AuthFromContext          func(*http.Request) AuthContext
	ReadJSON                 func(*http.Request, any) error
	Audit                    func(*http.Request, *string, string, string, string, string)
	WriteJSON                func(http.ResponseWriter, int, any)
	WriteError               func(http.ResponseWriter, int, string, string, *http.Request)
	WriteValidation          func(http.ResponseWriter, map[string]string, *http.Request)
	UploadObject             func(context.Context, string, string, string, io.Reader) (string, error)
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
