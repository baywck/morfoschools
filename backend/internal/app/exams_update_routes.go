package app

import (
	"net/http"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

func (a *App) handleUpdateExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateExam(w, r)
}
