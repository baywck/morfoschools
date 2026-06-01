package blueprints

import (
	"context"
	"strings"

	tenantdomain "morfoschools/backend/internal/domain/tenancy"
)

func ActiveCPElementNameExists(ctx context.Context, db Queryer, elemen string) (bool, error) {
	elemen = strings.TrimSpace(strings.ToLower(elemen))
	if elemen == "" {
		return true, nil
	}
	var exists bool
	err := db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1
			  FROM curriculum_cp_elements e
			  JOIN curriculum_cp_references r ON r.id = e.reference_id
			 WHERE r.status='active' AND lower(trim(e.name)) = $1
		)`, elemen).Scan(&exists)
	return exists, err
}

type TenantEducationProfileLoader func(ctx context.Context, tenantID string) (tenantdomain.EducationProfile, error)

func ValidateCPElementName(ctx context.Context, db Queryer, elemen string) map[string]string {
	elemen = strings.TrimSpace(elemen)
	if elemen == "" {
		return nil
	}
	exists, err := ActiveCPElementNameExists(ctx, db, elemen)
	if err != nil || !exists {
		return map[string]string{"elemenCp": "Elemen CP harus cocok dengan elemen kurikulum resmi"}
	}
	return nil
}

func ValidateCPElementPhase(ctx context.Context, db Queryer, loadProfile TenantEducationProfileLoader, tenantID, cpElementID, expectedPhase string) map[string]string {
	phase, err := ActiveCPElementPhase(ctx, db, cpElementID)
	if err != nil || phase == "" {
		return map[string]string{"cpElementId": "CP element not found"}
	}
	profile, err := loadProfile(ctx, tenantID)
	if err != nil {
		return map[string]string{"cpElementId": "Could not validate CP element phase"}
	}
	if !profile.AllowsPhase(phase) {
		return map[string]string{"cpElementId": "CP element phase is outside this tenant's enabled phases"}
	}
	if expectedPhase != "" && expectedPhase != phase {
		return map[string]string{"cpElementId": "CP element phase does not match selected kelas"}
	}
	return nil
}

func ActiveCPElementPhase(ctx context.Context, db Queryer, cpElementID string) (string, error) {
	var phase string
	err := db.QueryRowContext(ctx, `
		SELECT lower(r.phase)
		  FROM curriculum_cp_elements e
		  JOIN curriculum_cp_references r ON r.id = e.reference_id
		 WHERE e.id = $1 AND r.status = 'active'`, cpElementID).Scan(&phase)
	return phase, err
}
