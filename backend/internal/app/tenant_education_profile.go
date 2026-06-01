package app

import (
	"context"
	"strings"

	tenantdomain "morfoschools/backend/internal/domain/tenancy"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

func (a *App) validateTenantPhaseValue(ctx context.Context, tenantID, field, value string) map[string]string {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	phase := tenantdomain.GradeOrPhaseToPhase(value)
	if phase == "" {
		return map[string]string{field: "Must be phase A-F or grade level 1-12/I-XII"}
	}
	profile, err := tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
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
	profile, err := tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	if err != nil {
		return map[string]string{"gradeLevel": "Could not validate tenant grade range"}
	}
	if !profile.AllowsPhase(phase) {
		return map[string]string{"gradeLevel": "Grade level is outside this tenant's enabled phases"}
	}
	return nil
}
