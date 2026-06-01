package blueprints

import (
	"context"
	"testing"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	tenantdomain "morfoschools/backend/internal/domain/tenancy"
)

func TestValidateTenantKisiKisiPayloadRejectsTenantPhase(t *testing.T) {
	load := func(ctx context.Context, tenantID string) (tenantdomain.EducationProfile, error) {
		return tenantdomain.EducationProfile{EnabledPhases: []string{"A"}}, nil
	}
	smpKelas := "7"
	fields := ValidateTenantKisiKisiPayload(context.Background(), nil, load, "tenant-1", blueprintdomain.SlotPayload{Kelas: &smpKelas})
	if fields["kelas"] == "" {
		t.Fatalf("expected kelas phase validation error, got %v", fields)
	}
}

func TestValidateTenantKisiKisiPayloadAllowsTenantPhase(t *testing.T) {
	load := func(ctx context.Context, tenantID string) (tenantdomain.EducationProfile, error) {
		return tenantdomain.EducationProfile{EnabledPhases: []string{"A"}}, nil
	}
	kelas := "2"
	fields := ValidateTenantKisiKisiPayload(context.Background(), nil, load, "tenant-1", blueprintdomain.SlotPayload{Kelas: &kelas})
	if len(fields) != 0 {
		t.Fatalf("expected valid kelas, got %v", fields)
	}
}
