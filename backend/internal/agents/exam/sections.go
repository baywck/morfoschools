package exam

import (
	"context"
	"fmt"
	"strings"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

type CreateSectionArgs struct {
	ExamID      string `json:"examId"`
	Title       string `json:"title"`
	Description string `json:"description,omitempty"`
	SortOrder   *int   `json:"sortOrder,omitempty"`
}

type SectionWorkflowResult struct {
	ExamID    string
	SectionID string
	Title     string
}

func ValidateCreateSectionArgs(ctx context.Context, tenantID, userID string, args CreateSectionArgs, canWriteExam func(context.Context, string, string, string) bool) map[string]string {
	fields := map[string]string{}
	if strings.TrimSpace(args.ExamID) == "" {
		fields["examId"] = "Exam is required"
	}
	if strings.TrimSpace(args.Title) == "" {
		fields["title"] = "Section title is required"
	}
	if strings.TrimSpace(args.ExamID) != "" && !canWriteExam(ctx, tenantID, userID, strings.TrimSpace(args.ExamID)) {
		fields["examId"] = "Exam not found or you do not have write access"
	}
	return fields
}

func BuildCreateSectionPreview(ctx context.Context, db examsmodule.Queryer, tenantID string, args CreateSectionArgs) string {
	examTitle := examsmodule.LoadExamTitle(ctx, db, tenantID, args.ExamID, "exam aktif")
	lines := []string{
		"Saya akan membuat section baru di Questions Manager:",
		"",
		fmt.Sprintf("- Exam: %s", examTitle),
		fmt.Sprintf("- Section: %s", strings.TrimSpace(args.Title)),
	}
	if strings.TrimSpace(args.Description) != "" {
		lines = append(lines, fmt.Sprintf("- Deskripsi: %s", strings.TrimSpace(args.Description)))
	}
	lines = append(lines, "", "Konfirmasi dulu sebelum saya menyimpan data.")
	return strings.Join(lines, "\n")
}

func ExecuteCreateSection(ctx context.Context, db examsmodule.Queryer, tenantID, userID string, args CreateSectionArgs, canWriteExam func(context.Context, string, string, string) bool) (SectionWorkflowResult, error) {
	examID := strings.TrimSpace(args.ExamID)
	if !canWriteExam(ctx, tenantID, userID, examID) {
		return SectionWorkflowResult{}, fmt.Errorf("exam not found or no write access")
	}
	sortOrder := 0
	if args.SortOrder != nil {
		sortOrder = *args.SortOrder
	} else {
		var err error
		sortOrder, err = examsmodule.NextSectionSortOrder(ctx, db, tenantID, examID)
		if err != nil {
			return SectionWorkflowResult{}, err
		}
	}
	id, err := examsmodule.CreateAgentExamSection(ctx, db, tenantID, examID, args.Title, args.Description, sortOrder)
	if err != nil {
		return SectionWorkflowResult{}, err
	}
	return SectionWorkflowResult{ExamID: examID, SectionID: id, Title: strings.TrimSpace(args.Title)}, nil
}
