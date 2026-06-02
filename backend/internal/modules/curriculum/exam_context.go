package curriculum

import (
	"context"
	"net/http"
	"strings"
	"time"

	curriculumdomain "morfoschools/backend/internal/domain/curriculum"
	tenantdomain "morfoschools/backend/internal/domain/tenancy"
)

type ExamCurriculumContextInput struct {
	SubjectID    *string
	SubjectName  string
	SubjectCode  string
	GradeLevel   string
	UsesKisiKisi bool
}

type ExamCurriculumContext struct {
	Status      string          `json:"status"`
	Source      string          `json:"source"`
	SubjectID   *string         `json:"subjectId,omitempty"`
	SubjectName string          `json:"subjectName,omitempty"`
	SubjectCode string          `json:"subjectCode,omitempty"`
	GradeLevel  string          `json:"gradeLevel,omitempty"`
	LevelCode   string          `json:"levelCode,omitempty"`
	Phase       string          `json:"phase,omitempty"`
	Reference   *CPReferenceRow `json:"reference,omitempty"`
	Elements    []CPElementRow  `json:"elements"`
	Warnings    []string        `json:"warnings"`
}

func EnsureExamCurriculumContext(ctx context.Context, db Queryer, client *http.Client, input ExamCurriculumContextInput) (ExamCurriculumContext, error) {
	resp := ExamCurriculumContext{
		Status:      "not_applicable",
		Source:      "none",
		SubjectID:   input.SubjectID,
		SubjectName: input.SubjectName,
		SubjectCode: input.SubjectCode,
		GradeLevel:  input.GradeLevel,
		Elements:    []CPElementRow{},
	}
	if !input.UsesKisiKisi {
		return resp, nil
	}
	levelCode := curriculumdomain.CPLevelCodeForGrade(input.GradeLevel, tenantdomain.GradeLevelToPhase)
	phase := tenantdomain.GradeLevelToPhase(input.GradeLevel)
	resp.LevelCode = levelCode
	resp.Phase = phase
	if (input.SubjectName == "" && input.SubjectCode == "") || input.GradeLevel == "" || levelCode == "" || phase == "" {
		resp.Status = "missing"
		resp.Warnings = append(resp.Warnings, "CP resmi belum bisa dimuat karena mata pelajaran atau kelas exam belum lengkap.")
		return resp, nil
	}
	candidates := curriculumdomain.CPSubjectCodeCandidates(input.SubjectCode, input.SubjectName)
	for _, candidate := range candidates {
		ref, found, err := FindActiveCPReferenceBySubject(ctx, db, levelCode, candidate, phase)
		if err != nil {
			return resp, err
		}
		if found {
			resp.Status = "ready"
			resp.Source = "local_db"
			resp.Reference = &ref
			resp.Elements = ref.Elements
			if candidate != strings.ToLower(strings.TrimSpace(input.SubjectCode)) {
				resp.Warnings = append(resp.Warnings, "Kode subject lokal berbeda dengan kode CP resmi; CP dimuat memakai padanan resmi "+candidate+".")
			}
			return resp, nil
		}
	}
	fetchCtx, cancel := context.WithTimeout(ctx, 28*time.Second)
	defer cancel()
	for _, candidate := range candidates {
		seeded, fields, err := SeedKemendikCPReference(fetchCtx, db, client, levelCode, candidate, phase)
		if err == nil && len(fields) == 0 {
			resp.Status = "ready"
			resp.Source = "remote_fetch"
			resp.Reference = &seeded
			resp.Elements = seeded.Elements
			if candidate != strings.ToLower(strings.TrimSpace(input.SubjectCode)) {
				resp.Warnings = append(resp.Warnings, "Kode subject lokal berbeda dengan kode CP resmi; CP disinkronkan memakai padanan resmi "+candidate+".")
			}
			return resp, nil
		}
	}
	resp.Status = "missing"
	resp.Source = "remote_failed"
	resp.Warnings = append(resp.Warnings, "CP resmi belum tersedia di master data dan fetch Kemendikdasmen gagal. AI masih bisa membantu draft, tetapi CP/TP perlu diverifikasi manual.")
	return resp, nil
}
