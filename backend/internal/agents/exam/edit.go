package exam

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

type EditArgs struct {
	ExamID                string   `json:"examId,omitempty"`
	Title                 *string  `json:"title,omitempty"`
	Description           *string  `json:"description,omitempty"`
	SubjectID             *string  `json:"subjectId,omitempty"`
	SubjectName           string   `json:"subjectName,omitempty"`
	GradeLevel            *string  `json:"gradeLevel,omitempty"`
	ExamType              *string  `json:"examType,omitempty"`
	DurationMinutes       *int     `json:"durationMinutes,omitempty"`
	MaxScore              *float64 `json:"maxScore,omitempty"`
	PassingScore          *float64 `json:"passingScore,omitempty"`
	ShuffleQuestions      *bool    `json:"shuffleQuestions,omitempty"`
	ShuffleOptions        *bool    `json:"shuffleOptions,omitempty"`
	ShowResultImmediately *bool    `json:"showResultImmediately,omitempty"`
	UsesKisiKisi          *bool    `json:"usesKisiKisi,omitempty"`
}

type EditResult struct {
	ExamID      string
	BlueprintID string
}

func ValidateEditArgs(ctx context.Context, db examsmodule.Queryer, tenantID, userID string, args EditArgs, loadProfile tenancymodule.EducationProfileLoader) map[string]string {
	fields := map[string]string{}
	if strings.TrimSpace(args.ExamID) == "" {
		fields["examId"] = "Open an exam first or specify which exam to edit"
		return fields
	}
	if !examsmodule.ExamExists(ctx, db, tenantID, args.ExamID) {
		fields["examId"] = "Exam not found in this tenant"
		return fields
	}
	if args.Title != nil && strings.TrimSpace(*args.Title) == "" {
		fields["title"] = "Title cannot be empty"
	}
	if args.ExamType != nil && !ValidExamType(*args.ExamType) {
		fields["examType"] = "Exam type must be one of quiz, midterm, final, tryout, daily"
	}
	if args.GradeLevel != nil && strings.TrimSpace(*args.GradeLevel) != "" {
		for key, message := range tenancymodule.ValidateTenantGradeLevel(ctx, loadProfile, tenantID, *args.GradeLevel) {
			fields[key] = message
		}
	}
	if args.SubjectID != nil && strings.TrimSpace(*args.SubjectID) != "" {
		if !examsmodule.SubjectExists(ctx, db, tenantID, *args.SubjectID) {
			fields["subjectId"] = "Subject not found in this tenant"
		}
	} else if strings.TrimSpace(args.SubjectName) != "" {
		count := examsmodule.CountSubjectsByName(ctx, db, tenantID, args.SubjectName)
		if count == 0 {
			fields["subjectName"] = "Subject not found in this tenant"
		}
		if count > 1 {
			fields["subjectName"] = "Multiple subjects matched; choose subject explicitly"
		}
	}
	if !EditHasChanges(args) {
		fields["changes"] = "Tell me what exam detail should change"
	}
	return fields
}

func EditHasChanges(args EditArgs) bool {
	return args.Title != nil || args.Description != nil || args.SubjectID != nil || strings.TrimSpace(args.SubjectName) != "" || args.GradeLevel != nil || args.ExamType != nil || args.DurationMinutes != nil || args.MaxScore != nil || args.PassingScore != nil || args.ShuffleQuestions != nil || args.ShuffleOptions != nil || args.ShowResultImmediately != nil || args.UsesKisiKisi != nil
}

func BuildEditPreview(ctx context.Context, db examsmodule.Queryer, tenantID string, args EditArgs) string {
	name := examsmodule.LoadExamTitle(ctx, db, tenantID, args.ExamID, args.ExamID)
	lines := []string{"Saya akan mengubah detail exam:", "", fmt.Sprintf("- Exam: %s", name)}
	if args.Title != nil {
		lines = append(lines, fmt.Sprintf("- Judul baru: %s", strings.TrimSpace(*args.Title)))
	}
	if args.Description != nil {
		lines = append(lines, "- Deskripsi: diperbarui")
	}
	if args.SubjectName != "" {
		lines = append(lines, fmt.Sprintf("- Subject: %s", args.SubjectName))
	}
	if args.GradeLevel != nil {
		lines = append(lines, fmt.Sprintf("- Kelas: %s", strings.TrimSpace(*args.GradeLevel)))
	}
	if args.ExamType != nil {
		lines = append(lines, fmt.Sprintf("- Tipe: %s", *args.ExamType))
	}
	if args.DurationMinutes != nil {
		lines = append(lines, fmt.Sprintf("- Durasi: %d menit", *args.DurationMinutes))
	}
	if args.MaxScore != nil {
		lines = append(lines, fmt.Sprintf("- Max score: %.0f", *args.MaxScore))
	}
	if args.PassingScore != nil {
		lines = append(lines, fmt.Sprintf("- Passing score: %.0f", *args.PassingScore))
	}
	if args.UsesKisiKisi != nil {
		if *args.UsesKisiKisi {
			lines = append(lines, "- Kisi-kisi: aktif; container kosong/default akan dibuat jika belum ada")
		} else {
			lines = append(lines, "- Kisi-kisi: nonaktif")
		}
	}
	lines = append(lines, "", "Konfirmasi dulu sebelum saya menyimpan perubahan.")
	return strings.Join(lines, "\n")
}

func ExecuteEdit(ctx context.Context, db examsmodule.Transactioner, query examsmodule.Queryer, tenantID, userID string, args EditArgs) (EditResult, error) {
	if strings.TrimSpace(args.ExamID) == "" {
		return EditResult{}, fmt.Errorf("examId is required")
	}
	if (args.SubjectID == nil || strings.TrimSpace(*args.SubjectID) == "") && strings.TrimSpace(args.SubjectName) != "" {
		subjectID, err := examsmodule.ResolveSubjectIDByName(ctx, query, tenantID, args.SubjectName)
		if err != nil {
			return EditResult{}, err
		}
		args.SubjectID = &subjectID
	}
	state, err := examsmodule.LoadAgentEditExamState(ctx, query, tenantID, args.ExamID)
	if err != nil {
		if err == sql.ErrNoRows {
			return EditResult{}, fmt.Errorf("exam not found")
		}
		return EditResult{}, err
	}
	if state.OwnerID != userID {
		return EditResult{}, fmt.Errorf("only the exam owner can edit exam details via chat")
	}
	if args.UsesKisiKisi != nil && *args.UsesKisiKisi != state.UsesKisiKisi && state.Status != "draft" {
		return EditResult{}, fmt.Errorf("kisi-kisi toggle can only change while exam is draft")
	}
	ensureBlueprint := func(ctx context.Context, tx examsmodule.DBTX, tenantID, examID, title string) (string, error) {
		return blueprintsmodule.EnsureExamBlueprintWithTitle(ctx, tx, tenantID, examID, title)
	}
	result, err := examsmodule.ExecuteAgentEditExam(ctx, db, examsmodule.AgentEditExamCommand{
		ExamID:                args.ExamID,
		TenantID:              tenantID,
		Title:                 args.Title,
		Description:           args.Description,
		SubjectID:             args.SubjectID,
		GradeLevel:            args.GradeLevel,
		ExamType:              args.ExamType,
		DurationMinutes:       args.DurationMinutes,
		MaxScore:              args.MaxScore,
		PassingScore:          args.PassingScore,
		ShuffleQuestions:      args.ShuffleQuestions,
		ShuffleOptions:        args.ShuffleOptions,
		ShowResultImmediately: args.ShowResultImmediately,
		UsesKisiKisi:          args.UsesKisiKisi,
	}, ensureBlueprint)
	if err != nil {
		return EditResult{}, err
	}
	return EditResult{ExamID: args.ExamID, BlueprintID: result.BlueprintID}, nil
}
