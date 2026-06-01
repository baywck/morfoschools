package app

import (
	"context"
	"database/sql"
	"strings"

	tenantdomain "morfoschools/backend/internal/domain/tenancy"
)

type tenantEducationProfile = tenantdomain.EducationProfile

func defaultPhasesForSchoolType(schoolType string) []string {
	return tenantdomain.DefaultPhasesForSchoolType(schoolType)
}

func normalizeTenantEducationProfile(schoolType string, phases []string, includeVocational *bool) (tenantEducationProfile, map[string]string) {
	return tenantdomain.NormalizeEducationProfile(schoolType, phases, includeVocational)
}

func parseDBTextArray(value string) []string {
	return tenantdomain.ParseDBTextArray(value)
}

func gradeLevelToPhase(gradeLevel string) string {
	return tenantdomain.GradeLevelToPhase(gradeLevel)
}

func gradeOrPhaseToPhase(value string) string {
	return tenantdomain.GradeOrPhaseToPhase(value)
}

func tenantEducationProfileAllowsPhase(p tenantEducationProfile, phase string) bool {
	return p.AllowsPhase(phase)
}

func (a *App) validateTenantPhaseValue(ctx context.Context, tenantID, field, value string) map[string]string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	phase := tenantdomain.GradeOrPhaseToPhase(value)
	if phase == "" {
		return map[string]string{field: "Must be phase A-F or grade level 1-12/I-XII"}
	}
	profile, err := a.loadTenantEducationProfile(ctx, tenantID)
	if err != nil {
		return map[string]string{field: "Could not validate tenant enabled phases"}
	}
	if !profile.AllowsPhase(phase) {
		return map[string]string{field: "Value is outside this tenant's enabled phases"}
	}
	return nil
}

func (a *App) validateTenantGradeLevel(ctx context.Context, tenantID, gradeLevel string) map[string]string {
	gradeLevel = strings.TrimSpace(gradeLevel)
	if gradeLevel == "" {
		return nil
	}
	phase := tenantdomain.GradeLevelToPhase(gradeLevel)
	if phase == "" {
		return map[string]string{"gradeLevel": "Grade level must be 1-12 or I-XII"}
	}
	profile, err := a.loadTenantEducationProfile(ctx, tenantID)
	if err != nil {
		return map[string]string{"gradeLevel": "Could not validate tenant grade range"}
	}
	if !profile.AllowsPhase(phase) {
		return map[string]string{"gradeLevel": "Grade level is outside this tenant's enabled phases"}
	}
	return nil
}

func (a *App) loadTenantEducationProfile(ctx context.Context, tenantID string) (tenantEducationProfile, error) {
	var p tenantEducationProfile
	var phases string
	err := a.db.QueryRowContext(ctx, `SELECT school_type, array_to_string(enabled_phases, ','), include_vocational_subjects FROM tenants WHERE id = $1`, tenantID).Scan(&p.SchoolType, &phases, &p.IncludeVocationalSubjects)
	if err != nil {
		if err == sql.ErrNoRows {
			return tenantEducationProfile{}, err
		}
		return tenantEducationProfile{}, err
	}
	p.EnabledPhases = tenantdomain.ParseDBTextArray(phases)
	return p, nil
}
