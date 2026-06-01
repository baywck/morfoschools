package app

import (
	"context"
	"database/sql"
	"strings"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	tenantdomain "morfoschools/backend/internal/domain/tenancy"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

// validateMerdekaKisiKisiPayload is the shared policy for Kurikulum Merdeka
// blueprint/kisi-kisi metadata. It is intentionally UI-agnostic so manual
// forms, AI tools, inline magic actions, and slot executors all converge on
// the same rule set.
func validateMerdekaKisiKisiPayload(p slotPayload) map[string]string {
	return blueprintdomain.ValidateMerdekaSlotPayload(toDomainSlotPayload(p))
}

func mergeSlotPayload(current, patch slotPayload) slotPayload {
	return fromDomainSlotPayload(blueprintdomain.MergeSlotPayload(toDomainSlotPayload(current), toDomainSlotPayload(patch)))
}

func nullableStringPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	v := ns.String
	return &v
}

func nullableFloatPtr(nf sql.NullFloat64) *float64 {
	if !nf.Valid {
		return nil
	}
	v := nf.Float64
	return &v
}

func (a *App) loadSlotPayload(ctx context.Context, table, slotID string) (slotPayload, error) {
	p, err := blueprintsmodule.LoadSlotPayload(ctx, a.db, table, slotID)
	if err != nil {
		return slotPayload{}, err
	}
	return fromDomainSlotPayload(p), nil
}

func (a *App) validateTenantKisiKisiPayload(ctx context.Context, tenantID string, p slotPayload) map[string]string {
	errs := validateMerdekaKisiKisiPayload(p)
	if p.Kelas != nil {
		if phaseErrs := a.validateTenantPhaseValue(ctx, tenantID, "kelas", strings.TrimSpace(*p.Kelas)); len(phaseErrs) > 0 {
			for k, v := range phaseErrs {
				errs[k] = v
			}
		}
	}
	if p.ElemenCP != nil && strings.TrimSpace(*p.ElemenCP) != "" {
		fields := blueprintsmodule.ValidateCPElementName(ctx, a.db, strings.TrimSpace(*p.ElemenCP))
		for k, v := range fields {
			errs[k] = v
		}
	}
	if p.CPElementID != nil && strings.TrimSpace(*p.CPElementID) != "" {
		phaseFromKelas := ""
		if p.Kelas != nil {
			phaseFromKelas = tenantdomain.GradeLevelToPhase(*p.Kelas)
		}
		fields := blueprintsmodule.ValidateCPElementPhase(ctx, a.db, func(ctx context.Context, tenantID string) (tenantdomain.EducationProfile, error) {
			return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
		}, tenantID, strings.TrimSpace(*p.CPElementID), phaseFromKelas)
		for k, v := range fields {
			errs[k] = v
		}
	}
	return errs
}

func slotPayloadFromQuestionMeta(req struct {
	QuestionType        string
	Points              *float64
	CognitiveLevel      *string
	Difficulty          *string
	CPElementID         *string
	CapaianPembelajaran *string
	ElemenCP            *string
	TujuanPembelajaran  *string
	MateriPokok         *string
	Kelas               *string
	Semester            *string
	IndikatorSoal       *string
}) slotPayload {
	return slotPayload{
		CPElementID:         req.CPElementID,
		CapaianPembelajaran: req.CapaianPembelajaran,
		ElemenCP:            req.ElemenCP,
		TujuanPembelajaran:  req.TujuanPembelajaran,
		MateriPokok:         req.MateriPokok,
		Kelas:               req.Kelas,
		Semester:            req.Semester,
		IndikatorSoal:       req.IndikatorSoal,
		CognitiveLevel:      req.CognitiveLevel,
		Difficulty:          req.Difficulty,
		QuestionType:        &req.QuestionType,
		Points:              req.Points,
	}
}
