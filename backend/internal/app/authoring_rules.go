package app

import (
	"context"
	"strings"

	blueprintdomain "morfoschools/backend/internal/domain/blueprints"
	tenantdomain "morfoschools/backend/internal/domain/tenancy"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

func mergeSlotPayload(current, patch slotPayload) slotPayload {
	return fromDomainSlotPayload(blueprintdomain.MergeSlotPayload(toDomainSlotPayload(current), toDomainSlotPayload(patch)))
}

func (a *App) validateTenantKisiKisiPayload(ctx context.Context, tenantID string, p slotPayload) map[string]string {
	errs := blueprintdomain.ValidateMerdekaSlotPayload(toDomainSlotPayload(p))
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
