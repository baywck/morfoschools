package app

import (
	"context"
	"encoding/json"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	"regexp"
	"strings"

	agentruntime "morfoschools/backend/internal/agents/runtime"
	subjectsmodule "morfoschools/backend/internal/modules/subjects"
)

func (a *App) fallbackCreateExamIntent(ctx context.Context, tenantID, sessionID, message string) (agentIntentResponse, bool) {
	combined := strings.TrimSpace(message + "\n" + a.agentRecentPlainContext(ctx, sessionID))
	lower := strings.ToLower(combined)
	if !orchestrator.IsExamMutationCandidate(strings.ToLower(message)) {
		return agentIntentResponse{}, false
	}
	if !(strings.Contains(lower, "ujian") || strings.Contains(lower, "exam") || strings.Contains(lower, "tes") || strings.Contains(lower, "kuis")) {
		return agentIntentResponse{}, false
	}

	args := agentCreateExamArgs{ExamType: "quiz"}
	if strings.Contains(lower, "uas") || strings.Contains(lower, "akhir semester") || strings.Contains(lower, "akhir sekolah") || strings.Contains(lower, "kenaikan kelas") || strings.Contains(lower, "pat") || strings.Contains(lower, "sat") || strings.Contains(lower, "sumatif akhir") {
		args.ExamType = "final"
	}
	if strings.Contains(lower, "kisi-kisi") || strings.Contains(lower, "kisi kisi") {
		args.UsesKisiKisi = true
	}
	if grade := inferAgentGradeLevel(lower); grade != "" {
		args.GradeLevel = &grade
	}
	if subject := a.inferAgentSubjectName(ctx, tenantID, lower); subject != "" {
		args.SubjectName = subject
	}
	args.Title = buildFallbackExamTitle(lower, args)
	if strings.TrimSpace(args.Title) == "" || strings.EqualFold(args.Title, "Ujian Baru") {
		return agentIntentResponse{}, false
	}
	raw, _ := json.Marshal(args)
	return agentIntentResponse{Intent: string(orchestrator.WorkflowCreateExam), Workflow: string(orchestrator.WorkflowCreateExam), Args: raw}, true
}

func (a *App) agentRecentPlainContext(ctx context.Context, sessionID string) string {
	if sessionID == "" {
		return ""
	}
	parts, err := agentruntime.LoadRecentMessageContents(ctx, a.db, sessionID, 6)
	if err != nil {
		return ""
	}
	return strings.Join(parts, "\n")
}

func inferAgentGradeLevel(lower string) string {
	re := regexp.MustCompile(`kelas\s*(\d{1,2})`)
	m := re.FindStringSubmatch(lower)
	if len(m) == 2 {
		return m[1]
	}
	return ""
}

func (a *App) inferAgentSubjectName(ctx context.Context, tenantID, lower string) string {
	names, err := subjectsmodule.ListSubjectNamesByLength(ctx, a.db, tenantID)
	if err != nil {
		return ""
	}
	for _, name := range names {
		if strings.Contains(lower, strings.ToLower(name)) {
			return name
		}
	}
	return ""
}

func buildFallbackExamTitle(lower string, args agentCreateExamArgs) string {
	subject := strings.TrimSpace(args.SubjectName)
	grade := ""
	if args.GradeLevel != nil && strings.TrimSpace(*args.GradeLevel) != "" {
		grade = " - Kelas " + strings.TrimSpace(*args.GradeLevel)
	}
	kind := "Ujian"
	if strings.Contains(lower, "akhir sekolah") {
		kind = "Ujian Akhir Sekolah"
	} else if strings.Contains(lower, "kenaikan kelas") || strings.Contains(lower, "pat") || strings.Contains(lower, "sat") || strings.Contains(lower, "sumatif akhir") {
		kind = "Ujian Kenaikan Kelas"
	} else if strings.Contains(lower, "uas") || strings.Contains(lower, "akhir semester") {
		kind = "Ujian Akhir Semester"
	}
	if subject != "" {
		return strings.TrimSpace(kind + " " + subject + grade)
	}
	return strings.TrimSpace(kind + grade)
}
