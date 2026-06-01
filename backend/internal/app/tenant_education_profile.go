package app

import (
	"context"

	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

func (a *App) validateTenantPhaseValue(ctx context.Context, tenantID, field, value string) map[string]string {
	return tenancymodule.ValidateTenantPhaseValue(ctx, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, field, value)
}

func (a *App) validateTenantGradeLevel(ctx context.Context, tenantID, gradeLevel string) map[string]string {
	return tenancymodule.ValidateTenantGradeLevel(ctx, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, gradeLevel)
}
