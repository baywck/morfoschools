package tenancy

import (
	"context"
	"errors"
	"testing"
)

func TestValidateTenantGradeLevel(t *testing.T) {
	load := func(ctx context.Context, tenantID string) (EducationProfile, error) {
		return EducationProfile{EnabledPhases: []string{"A", "B"}}, nil
	}
	if fields := ValidateTenantGradeLevel(context.Background(), load, "tenant-1", "2"); len(fields) != 0 {
		t.Fatalf("expected grade 2 to be valid, got %v", fields)
	}
	if fields := ValidateTenantGradeLevel(context.Background(), load, "tenant-1", "9"); fields["gradeLevel"] == "" {
		t.Fatalf("expected grade 9 to be rejected, got %v", fields)
	}
	if fields := ValidateTenantGradeLevel(context.Background(), load, "tenant-1", "TK"); fields["gradeLevel"] == "" {
		t.Fatalf("expected invalid grade to be rejected, got %v", fields)
	}
}

func TestValidateTenantPhaseValue(t *testing.T) {
	load := func(ctx context.Context, tenantID string) (EducationProfile, error) {
		return EducationProfile{EnabledPhases: []string{"A"}}, nil
	}
	if fields := ValidateTenantPhaseValue(context.Background(), load, "tenant-1", "gradeOrPhase", "fase A"); len(fields) != 0 {
		t.Fatalf("expected phase A to be valid, got %v", fields)
	}
	if fields := ValidateTenantPhaseValue(context.Background(), load, "tenant-1", "gradeOrPhase", "fase C"); fields["gradeOrPhase"] == "" {
		t.Fatalf("expected phase C to be rejected, got %v", fields)
	}
}

func TestValidateTenantPhaseValueLoaderError(t *testing.T) {
	load := func(ctx context.Context, tenantID string) (EducationProfile, error) {
		return EducationProfile{}, errors.New("db down")
	}
	if fields := ValidateTenantPhaseValue(context.Background(), load, "tenant-1", "kelas", "1"); fields["kelas"] == "" {
		t.Fatalf("expected loader error field, got %v", fields)
	}
}
