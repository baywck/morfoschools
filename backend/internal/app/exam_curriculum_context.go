package app

import (
	"context"
	"net/http"

	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	curriculummodule "morfoschools/backend/internal/modules/curriculum"
	examsmodule "morfoschools/backend/internal/modules/exams"
)

type examCurriculumContextResponse = curriculummodule.ExamCurriculumContext

func discussionPromptInputFromApp(examID string, curr examCurriculumContextResponse) orchestrator.DiscussionPromptInput {
	out := orchestrator.DiscussionPromptInput{ExamID: examID, SubjectName: curr.SubjectName, GradeLevel: curr.GradeLevel, Phase: curr.Phase, CPStatus: curr.Status, CPSource: curr.Source, Warnings: curr.Warnings}
	if curr.Reference != nil {
		out.GeneralCP = curr.Reference.GeneralCP
	}
	for _, element := range curr.Elements {
		out.Elements = append(out.Elements, orchestrator.DiscussionPromptElement{Name: element.Name, Content: element.Content})
	}
	return out
}

func examCurriculumInputFromApp(curr examCurriculumContextResponse) orchestrator.ExamCurriculumContextInput {
	out := orchestrator.ExamCurriculumContextInput{SubjectName: curr.SubjectName, GradeLevel: curr.GradeLevel, Phase: curr.Phase, CPStatus: curr.Status, CPSource: curr.Source, Warnings: curr.Warnings}
	if curr.Reference != nil {
		out.GeneralCP = curr.Reference.GeneralCP
	}
	for _, element := range curr.Elements {
		out.Elements = append(out.Elements, orchestrator.CurriculumElementInput{Name: element.Name, Content: element.Content})
	}
	return out
}

func (a *App) registerExamCurriculumContextRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/exams/{id}/curriculum-context", a.handleGetExamCurriculumContext)
}

func (a *App) handleGetExamCurriculumContext(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	resp, err := a.ensureExamCurriculumContext(r.Context(), tenantID, examID)
	if err != nil {
		a.logger.Error("ensure exam curriculum context failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "curriculum_context_failed", "Could not load curriculum context", r)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) ensureExamCurriculumContext(ctx context.Context, tenantID, examID string) (examCurriculumContextResponse, error) {
	info, err := examsmodule.LoadCurriculumContextExamInfo(ctx, a.db, tenantID, examID)
	if err != nil {
		return examCurriculumContextResponse{}, err
	}
	var subjectID *string
	if info.SubjectID.Valid {
		subjectID = &info.SubjectID.String
	}
	return curriculummodule.EnsureExamCurriculumContext(ctx, a.db, http.DefaultClient, curriculummodule.ExamCurriculumContextInput{
		SubjectID:    subjectID,
		SubjectName:  info.SubjectName,
		SubjectCode:  info.SubjectCode,
		GradeLevel:   info.GradeLevel,
		UsesKisiKisi: info.UsesKisiKisi,
	})
}
