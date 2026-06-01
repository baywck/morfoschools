package tenancy

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"

	tenantdomain "morfoschools/backend/internal/domain/tenancy"
)

type AuthContext struct{ UserID string }

type EducationProfile = tenantdomain.EducationProfile

type Queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Deps struct {
	DB                     *sql.DB
	Logger                 *slog.Logger
	RequirePermission      func(http.ResponseWriter, *http.Request, string) bool
	RequireCSRF            func(http.ResponseWriter, *http.Request) bool
	AuthFromContext        func(*http.Request) AuthContext
	Audit                  func(*http.Request, *string, string, string, string, string)
	WriteJSON              func(http.ResponseWriter, int, any)
	WriteError             func(http.ResponseWriter, int, string, string, *http.Request)
	WriteValidation        func(http.ResponseWriter, map[string]string, *http.Request)
	UploadTenantLogo       func(context.Context, string, string, io.Reader) (string, error)
	TenantLogoObjectKey    func(string, string, string) string
	AllowedLogoContentType func(string) bool
}

type Handler struct{ deps Deps }

func NewHandler(deps Deps) *Handler { return &Handler{deps: deps} }
func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func NormalizeTenantEducationProfile(schoolType string, phases []string, includeVocational *bool) (EducationProfile, map[string]string) {
	return tenantdomain.NormalizeEducationProfile(schoolType, phases, includeVocational)
}

func ParseDBTextArray(value string) []string {
	return tenantdomain.ParseDBTextArray(value)
}

func LoadTenantEducationProfile(ctx context.Context, db Queryer, tenantID string) (EducationProfile, error) {
	var p EducationProfile
	var phases string
	err := db.QueryRowContext(ctx, `SELECT school_type, array_to_string(enabled_phases, ','), include_vocational_subjects FROM tenants WHERE id = $1`, tenantID).Scan(&p.SchoolType, &phases, &p.IncludeVocationalSubjects)
	if err != nil {
		return EducationProfile{}, err
	}
	p.EnabledPhases = tenantdomain.ParseDBTextArray(phases)
	return p, nil
}

func normalizeTenantEducationProfile(schoolType string, phases []string, includeVocational *bool) (EducationProfile, map[string]string) {
	return NormalizeTenantEducationProfile(schoolType, phases, includeVocational)
}

func parseDBTextArray(value string) []string {
	return ParseDBTextArray(value)
}

func (h *Handler) loadTenantEducationProfile(ctx context.Context, tenantID string) (EducationProfile, error) {
	return LoadTenantEducationProfile(ctx, h.deps.DB, tenantID)
}
