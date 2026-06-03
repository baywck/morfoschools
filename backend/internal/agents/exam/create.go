package exam

import (
	"context"
	"fmt"
	"strings"

	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	examsmodule "morfoschools/backend/internal/modules/exams"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

type CreateArgs struct {
	Title                 string   `json:"title"`
	Description           string   `json:"description,omitempty"`
	SubjectID             *string  `json:"subjectId,omitempty"`
	SubjectName           string   `json:"subjectName,omitempty"`
	GradeLevel            *string  `json:"gradeLevel,omitempty"`
	ExamType              string   `json:"examType,omitempty"`
	DurationMinutes       *int     `json:"durationMinutes,omitempty"`
	MaxScore              *float64 `json:"maxScore,omitempty"`
	PassingScore          *float64 `json:"passingScore,omitempty"`
	ShuffleQuestions      bool     `json:"shuffleQuestions,omitempty"`
	ShuffleOptions        bool     `json:"shuffleOptions,omitempty"`
	ShowResultImmediately bool     `json:"showResultImmediately,omitempty"`
	UsesKisiKisi          bool     `json:"usesKisiKisi,omitempty"`
}

type CreateResult struct {
	ExamID           string
	DefaultSectionID string
	BlueprintID      string
	UsesKisiKisi     bool
}

func ValidateCreateArgs(ctx context.Context, db examsmodule.Queryer, tenantID string, args CreateArgs, loadProfile tenancymodule.EducationProfileLoader) map[string]string {
	fields := map[string]string{}
	if strings.TrimSpace(args.Title) == "" {
		fields["title"] = "Title is required"
	}
	if args.ExamType == "" {
		args.ExamType = "quiz"
	}
	if !ValidExamType(args.ExamType) {
		fields["examType"] = "Exam type must be one of quiz, midterm, final, tryout, daily"
	}
	if args.GradeLevel != nil {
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
	return fields
}

func ValidExamType(v string) bool {
	switch v {
	case "quiz", "midterm", "final", "tryout", "daily":
		return true
	default:
		return false
	}
}

func BuildCreatePreview(args CreateArgs) string {
	examType := args.ExamType
	if examType == "" {
		examType = "quiz"
	}
	lines := []string{
		"Saya akan membuat exam baru:",
		"",
		fmt.Sprintf("- Judul: %s", strings.TrimSpace(args.Title)),
		fmt.Sprintf("- Tipe: %s", examType),
	}
	if args.GradeLevel != nil && strings.TrimSpace(*args.GradeLevel) != "" {
		lines = append(lines, fmt.Sprintf("- Kelas: %s", strings.TrimSpace(*args.GradeLevel)))
	}
	if args.DurationMinutes != nil {
		lines = append(lines, fmt.Sprintf("- Durasi: %d menit", *args.DurationMinutes))
	}
	if args.UsesKisiKisi {
		lines = append(lines, "- Kisi-kisi: aktif; akan dibuat container kisi-kisi kosong/default")
	} else {
		lines = append(lines, "- Kisi-kisi: tidak aktif")
	}
	lines = append(lines, "", "Konfirmasi dulu sebelum saya menyimpan data.")
	return strings.Join(lines, "\n")
}

func ExecuteCreate(ctx context.Context, db examsmodule.Transactioner, query examsmodule.Queryer, tenantID, userID string, args CreateArgs) (CreateResult, error) {
	if args.ExamType == "" {
		args.ExamType = "quiz"
	}
	if (args.SubjectID == nil || strings.TrimSpace(*args.SubjectID) == "") && strings.TrimSpace(args.SubjectName) != "" {
		subjectID, err := examsmodule.ResolveSubjectIDByName(ctx, query, tenantID, args.SubjectName)
		if err != nil {
			return CreateResult{}, err
		}
		args.SubjectID = &subjectID
	}
	maxScore := 100.0
	if args.MaxScore != nil {
		maxScore = *args.MaxScore
	}
	passingScore := 70.0
	if args.PassingScore != nil {
		passingScore = *args.PassingScore
	}
	ensureBlueprint := func(ctx context.Context, tx examsmodule.DBTX, tenantID, examID, title string) (string, error) {
		return blueprintsmodule.EnsureExamBlueprintWithTitle(ctx, tx, tenantID, examID, title)
	}
	created, err := examsmodule.ExecuteAgentCreateExam(ctx, db, examsmodule.AgentCreateExamCommand{
		TenantID:              tenantID,
		UserID:                userID,
		Title:                 args.Title,
		Description:           args.Description,
		SubjectID:             args.SubjectID,
		GradeLevel:            args.GradeLevel,
		ExamType:              args.ExamType,
		DurationMinutes:       args.DurationMinutes,
		MaxScore:              maxScore,
		PassingScore:          passingScore,
		ShuffleQuestions:      args.ShuffleQuestions,
		ShuffleOptions:        args.ShuffleOptions,
		ShowResultImmediately: args.ShowResultImmediately,
		UsesKisiKisi:          args.UsesKisiKisi,
	}, ensureBlueprint)
	if err != nil {
		return CreateResult{}, err
	}
	return CreateResult{ExamID: created.ExamID, DefaultSectionID: created.DefaultSectionID, BlueprintID: created.BlueprintID, UsesKisiKisi: args.UsesKisiKisi}, nil
}
