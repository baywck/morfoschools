package tenancy

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

type AuthContext struct{ UserID string }

type EducationProfile struct {
	SchoolType                string
	EnabledPhases             []string
	IncludeVocationalSubjects bool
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

func defaultPhasesForSchoolType(schoolType string) []string {
	switch schoolType {
	case "sd":
		return []string{"a", "b", "c"}
	case "smp":
		return []string{"d"}
	case "sma", "smk":
		return []string{"e", "f"}
	default:
		return []string{"e", "f"}
	}
}
func normalizeTenantEducationProfile(schoolType string, phases []string, includeVocational *bool) (EducationProfile, map[string]string) {
	fields := map[string]string{}
	schoolType = strings.ToLower(strings.TrimSpace(schoolType))
	switch schoolType {
	case "sd", "smp", "sma", "smk", "mixed":
	default:
		fields["schoolType"] = "School type must be sd, smp, sma, smk, or mixed"
	}
	if len(phases) == 0 || schoolType != "mixed" {
		phases = defaultPhasesForSchoolType(schoolType)
	}
	seen := map[string]bool{}
	clean := make([]string, 0, len(phases))
	for _, phase := range phases {
		phase = strings.ToLower(strings.TrimSpace(phase))
		if phase == "" {
			continue
		}
		if phase < "a" || phase > "f" || len(phase) != 1 {
			fields["enabledPhases"] = "Phases must be A-F"
			continue
		}
		if !seen[phase] {
			seen[phase] = true
			clean = append(clean, phase)
		}
	}
	if len(clean) == 0 {
		fields["enabledPhases"] = "At least one phase is required"
	}
	vocational := schoolType == "smk"
	if schoolType == "mixed" && includeVocational != nil {
		vocational = *includeVocational
	}
	if schoolType != "smk" && schoolType != "mixed" {
		vocational = false
	}
	return EducationProfile{schoolType, clean, vocational}, fields
}
func parseDBTextArray(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.ToLower(strings.TrimSpace(part))
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}
func (h *Handler) loadTenantEducationProfile(ctx context.Context, tenantID string) (EducationProfile, error) {
	var p EducationProfile
	var phases string
	err := h.deps.DB.QueryRowContext(ctx, `SELECT school_type, array_to_string(enabled_phases, ','), include_vocational_subjects FROM tenants WHERE id = $1`, tenantID).Scan(&p.SchoolType, &phases, &p.IncludeVocationalSubjects)
	if err != nil {
		return EducationProfile{}, err
	}
	p.EnabledPhases = parseDBTextArray(phases)
	return p, nil
}

var _ = strconv.Itoa
