package academic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"morfoschools/backend/internal/platform/httpx"
)

type Deps struct {
	DB                     *sql.DB
	Logger                 *slog.Logger
	RequirePermission      func(http.ResponseWriter, *http.Request, string) bool
	RequireEffectiveTenant func(http.ResponseWriter, *http.Request) string
	RequireCSRF            func(http.ResponseWriter, *http.Request) bool
	AuthFromContext        func(r *http.Request) AuthContext
	Audit                  func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string)
	WriteJSON              func(http.ResponseWriter, int, any)
	WriteError             func(http.ResponseWriter, int, string, string, *http.Request)
	WriteValidation        func(http.ResponseWriter, map[string]string, *http.Request)
	ValidateGradeLevel     func(context.Context, string, string) map[string]string
}

type Handler struct {
	deps                  Deps
	academicYearService   *AcademicYearService
	classSectionService   *ClassSectionService
	teacherSubjectService *TeacherSubjectService
	courseService         *CourseService
	programService        *ProgramService
}

func NewHandler(deps Deps) *Handler {
	return &Handler{
		deps:                  deps,
		academicYearService:   NewAcademicYearService(NewAcademicYearRepository(deps.DB)),
		classSectionService:   NewClassSectionService(NewClassSectionRepository(deps.DB), deps.ValidateGradeLevel),
		teacherSubjectService: NewTeacherSubjectService(NewTeacherSubjectRepository(deps.DB)),
		courseService:         NewCourseService(NewCourseRepository(deps.DB)),
		programService:        NewProgramService(NewProgramRepository(deps.DB)),
	}
}

func (h *Handler) RegisterAcademicYearRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/academic-years", h.handleListAcademicYears)
	mux.HandleFunc("POST /api/v1/academic-years", h.handleCreateAcademicYear)
	mux.HandleFunc("PATCH /api/v1/academic-years/{id}", h.handleUpdateAcademicYear)
	mux.HandleFunc("PATCH /api/v1/academic-years/{id}/archive", h.handleArchiveAcademicYear)
}

func (h *Handler) handleListAcademicYears(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	years, total, err := h.academicYearService.List(r.Context(), tenantID, AcademicYearListFilter{
		Status: httpx.QueryString(r, "status", ""),
		Limit:  p.PageSize,
		Offset: p.Offset,
	})
	if err != nil {
		h.deps.Logger.Error("list academic years failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "academic_years_lookup_failed", "Could not load academic years", r)
		return
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(years, p, total))
}

func (h *Handler) handleCreateAcademicYear(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	var req struct {
		Code     string `json:"code"`
		Name     string `json:"name"`
		StartsOn string `json:"startsOn"`
		EndsOn   string `json:"endsOn"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	year, err := h.academicYearService.Create(r.Context(), tenantID, CreateAcademicYearInput{
		Code:     req.Code,
		Name:     req.Name,
		StartsOn: req.StartsOn,
		EndsOn:   req.EndsOn,
	})
	if err != nil {
		if h.writeServiceError(w, r, err, "Academic year not found") {
			return
		}
		h.deps.Logger.Error("insert academic year failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create academic year", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "academic_years.create", "academic_year", year.ID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": year.ID, "code": year.Code, "name": year.Name, "status": year.Status})
}

func (h *Handler) handleUpdateAcademicYear(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	yearID := r.PathValue("id")
	var req struct {
		Name     *string `json:"name"`
		StartsOn *string `json:"startsOn"`
		EndsOn   *string `json:"endsOn"`
		Status   *string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if err := h.academicYearService.Update(r.Context(), tenantID, yearID, UpdateAcademicYearInput(req)); err != nil {
		if h.writeServiceError(w, r, err, "Academic year not found") {
			return
		}
		h.deps.Logger.Error("update academic year failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update academic year", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "academic_years.update", "academic_year", yearID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": yearID, "status": "updated"})
}

func (h *Handler) handleArchiveAcademicYear(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	yearID := r.PathValue("id")
	if err := h.academicYearService.Archive(r.Context(), tenantID, yearID); err != nil {
		if h.writeServiceError(w, r, err, "Academic year not found") {
			return
		}
		h.deps.Logger.Error("archive academic year failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive academic year", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "academic_years.archive", "academic_year", yearID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "archived"})
}

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error, notFoundMessage string) bool {
	var validationErr ValidationError
	if errors.As(err, &validationErr) {
		h.deps.WriteValidation(w, validationErr.Fields, r)
		return true
	}
	var notFoundErr NotFoundError
	if errors.As(err, &notFoundErr) {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", notFoundMessage, r)
		return true
	}
	return false
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
