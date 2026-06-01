package exams

import (
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
)

type ExamAction = collabdomain.AccessAction

const ActionWrite = collabdomain.ActionWrite

type AuthContext struct{ UserID string }

type Deps struct {
	DB                     *sql.DB
	Logger                 *slog.Logger
	RequirePermission      func(http.ResponseWriter, *http.Request, string) bool
	RequireEffectiveTenant func(http.ResponseWriter, *http.Request) string
	RequireCSRF            func(http.ResponseWriter, *http.Request) bool
	RequireExamAccess      func(http.ResponseWriter, *http.Request, string, ExamAction) bool
	AuthFromContext        func(*http.Request) AuthContext
	Audit                  func(*http.Request, *string, string, string, string, string)
	WriteJSON              func(http.ResponseWriter, int, any)
	WriteError             func(http.ResponseWriter, int, string, string, *http.Request)
	WriteValidation        func(http.ResponseWriter, map[string]string, *http.Request)
}

type Handler struct{ deps Deps }

func NewHandler(deps Deps) *Handler { return &Handler{deps: deps} }
func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
func joinComma(parts []string) string { return strings.Join(parts, ", ") }
