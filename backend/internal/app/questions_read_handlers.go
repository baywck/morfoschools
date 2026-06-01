package app

import (
	"net/http"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

func (a *App) handleListQuestions(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListQuestions(w, r)
}

func (a *App) handleGetQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetQuestion(w, r)
}

func (a *App) loadOptions(r *http.Request, questionID string) []questionOption {
	items := examsmodule.NewHandler(a.examModuleDeps()).LoadOptions(r, questionID)
	out := make([]questionOption, 0, len(items))
	for _, item := range items {
		out = append(out, questionOption(item))
	}
	return out
}
