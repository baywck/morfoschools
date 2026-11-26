package people

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
)

type DBExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

type AuthContext struct{ UserID string }

type Deps struct {
	DB                         *sql.DB
	Logger                     *slog.Logger
	RequirePermission          func(http.ResponseWriter, *http.Request, string) bool
	RequireAnyPermission       func(http.ResponseWriter, *http.Request, ...string) bool
	RequireEffectiveTenant     func(http.ResponseWriter, *http.Request) string
	RequireCSRF                func(http.ResponseWriter, *http.Request) bool
	AuthFromContext            func(*http.Request) AuthContext
	Audit                      func(*http.Request, *string, string, string, string, string)
	WriteJSON                  func(http.ResponseWriter, int, any)
	WriteError                 func(http.ResponseWriter, int, string, string, *http.Request)
	WriteValidation            func(http.ResponseWriter, map[string]string, *http.Request)
	UserIDForProfile           func(context.Context, DBExecer, string, string) (string, error)
	CascadeArchiveUserIfOrphan func(context.Context, DBExecer, string) (bool, error)
	RestoreProfile             func(context.Context, DBExecer, string, string, string) error
	RestoreUser                func(context.Context, DBExecer, string, string) (string, bool, error)
	HashPassword               func(string) (string, error)
}

type Handler struct{ deps Deps }

func NewHandler(deps Deps) *Handler { return &Handler{deps: deps} }

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
