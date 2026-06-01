package app

import (
	"net/http"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

func (a *App) handleCreateOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateOption(w, r)
}

func (a *App) handleUpdateOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateOption(w, r)
}

func (a *App) handleDeleteOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteOption(w, r)
}
