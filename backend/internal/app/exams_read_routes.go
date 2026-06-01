package app

import (
	"net/http"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

func (a *App) handleListExams(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListExams(w, r)
}

func (a *App) handleGetExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetExam(w, r)
}
