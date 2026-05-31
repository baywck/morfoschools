package subjects

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"morfoschools/backend/internal/platform/httpx"
)

type AuthContext struct {
	UserID string
}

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
}

type Handler struct {
	deps    Deps
	service *Service
}

func NewHandler(deps Deps) *Handler {
	return &Handler{deps: deps, service: NewService(NewRepository(deps.DB))}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/subjects", h.handleListSubjects)
	mux.HandleFunc("POST /api/v1/subjects", h.handleCreateSubject)
	mux.HandleFunc("PATCH /api/v1/subjects/{id}", h.handleUpdateSubject)
	mux.HandleFunc("PATCH /api/v1/subjects/{id}/archive", h.handleArchiveSubject)
	mux.HandleFunc("GET /api/v1/subjects/{id}/teachers", h.handleListSubjectTeachers)
}

func (h *Handler) handleListSubjects(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	subjects, total, err := h.service.List(r.Context(), tenantID, ListFilter{
		Search: httpx.QueryString(r, "search", ""),
		Status: httpx.QueryString(r, "status", ""),
		Limit:  p.PageSize,
		Offset: p.Offset,
	})
	if err != nil {
		h.deps.Logger.Error("list subjects failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "subjects_lookup_failed", "Could not load subjects", r)
		return
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(subjects, p, total))
}

func (h *Handler) handleCreateSubject(w http.ResponseWriter, r *http.Request) {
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
		Code        string `json:"code"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	subject, err := h.service.Create(r.Context(), tenantID, CreateInput{Name: req.Name, Description: req.Description})
	if err != nil {
		if h.writeServiceError(w, r, err, "create_failed", "Could not create subject") {
			return
		}
		h.deps.Logger.Error("insert subject failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create subject", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "subjects.create", "subject", subject.ID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": subject.ID, "code": subject.Code, "name": subject.Name, "status": subject.Status})
}

func (h *Handler) handleUpdateSubject(w http.ResponseWriter, r *http.Request) {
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

	subjectID := r.PathValue("id")
	var req struct {
		Name        *string `json:"name"`
		Code        *string `json:"code"`
		Description *string `json:"description"`
		Status      *string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	err := h.service.Update(r.Context(), tenantID, subjectID, UpdateInput{Name: req.Name, Description: req.Description, Status: req.Status})
	if err != nil {
		if h.writeServiceError(w, r, err, "update_failed", "Could not update subject") {
			return
		}
		h.deps.Logger.Error("update subject failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "update_failed", "Could not update subject", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "subjects.update", "subject", subjectID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": subjectID, "status": "updated"})
}

func (h *Handler) handleArchiveSubject(w http.ResponseWriter, r *http.Request) {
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

	subjectID := r.PathValue("id")
	if err := h.service.Archive(r.Context(), tenantID, subjectID); err != nil {
		if h.writeServiceError(w, r, err, "archive_failed", "Could not archive subject") {
			return
		}
		h.deps.Logger.Error("archive subject failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive subject", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "subjects.archive", "subject", subjectID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"status": "archived"})
}

func (h *Handler) handleListSubjectTeachers(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "academic:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	teachers, err := h.service.ListTeachers(r.Context(), tenantID, r.PathValue("id"))
	if err != nil {
		h.deps.Logger.Error("list subject teachers failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "lookup_failed", "Could not load teachers", r)
		return
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"data": teachers})
}

func (h *Handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error, fallbackCode, fallbackMessage string) bool {
	var validationErr ValidationError
	if errors.As(err, &validationErr) {
		h.deps.WriteValidation(w, validationErr.Fields, r)
		return true
	}
	var notFoundErr NotFoundError
	if errors.As(err, &notFoundErr) {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Subject not found", r)
		return true
	}
	_ = fallbackCode
	_ = fallbackMessage
	return false
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
