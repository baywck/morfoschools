package app

import (
	"context"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

func (a *App) validateTenantKisiKisiPayload(ctx context.Context, tenantID string, p slotPayload) map[string]string {
	return blueprintsmodule.ValidateTenantKisiKisiPayload(ctx, a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(p))
}
