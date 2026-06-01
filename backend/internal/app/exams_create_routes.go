package app

import (
	"net/http"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

func (a *App) handleCreateExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateExam(w, r)
}
