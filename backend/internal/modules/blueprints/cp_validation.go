package blueprints

import (
	"context"
	"strings"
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

func ActiveCPElementPhase(ctx context.Context, db Queryer, cpElementID string) (string, error) {
	var phase string
	err := db.QueryRowContext(ctx, `
		SELECT lower(r.phase)
		  FROM curriculum_cp_elements e
		  JOIN curriculum_cp_references r ON r.id = e.reference_id
		 WHERE e.id = $1 AND r.status = 'active'`, cpElementID).Scan(&phase)
	return phase, err
}
