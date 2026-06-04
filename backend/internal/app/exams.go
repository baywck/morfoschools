package app

import (
	"net/http"

	examsmodule "morfoschools/backend/internal/modules/exams"
)

// Exams: list, create, edit, archive, restore, publish.
//
// RBAC:
//   exams:read   for list/get
//   exams:write  for create/update/archive/publish
// Teachers may only author exams whose subject is in their teacher_subjects.
// Admins are unrestricted within their tenant. Enforcement lives in the exams module.

func (a *App) registerExamRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/exams", a.handleListExams)
	mux.HandleFunc("POST /api/v1/exams", a.handleCreateExam)
	mux.HandleFunc("GET /api/v1/exams/{id}", a.handleGetExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}", a.handleUpdateExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/publish", a.handlePublishExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/archive", a.handleArchiveExam)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/restore", a.handleRestoreExam)
	mux.HandleFunc("DELETE /api/v1/exams/{id}", a.handleHardDeleteExam)
}

// From exams_create_routes.go
func (a *App) handleCreateExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateExam(w, r)
}

// From exams_read_routes.go
func (a *App) handleListExams(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListExams(w, r)
}

func (a *App) handleGetExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetExam(w, r)
}

// From exams_update_routes.go
func (a *App) handleUpdateExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateExam(w, r)
}

// From exams_lifecycle_handlers.go
func (a *App) handlePublishExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandlePublishExam(w, r)
}

func (a *App) handleArchiveExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleArchiveExam(w, r)
}

func (a *App) handleHardDeleteExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleHardDeleteExam(w, r)
}

func (a *App) handleRestoreExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleRestoreExam(w, r)
}
