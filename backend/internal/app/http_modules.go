package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	blueprint "morfoschools/backend/internal/agents/blueprint"
	orchestrator "morfoschools/backend/internal/agents/orchestrator"
	blueprintsdomain "morfoschools/backend/internal/domain/blueprints"
	collabdomain "morfoschools/backend/internal/domain/collaboration"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	blueprintsmodule "morfoschools/backend/internal/modules/blueprints"
	collabmodule "morfoschools/backend/internal/modules/collaboration"
	curriculummodule "morfoschools/backend/internal/modules/curriculum"
	examsmodule "morfoschools/backend/internal/modules/exams"
	"morfoschools/backend/internal/platform/ai"
	"morfoschools/backend/internal/platform/httpx"
	"net/http"
	"strconv"
	"strings"

	academicmodule "morfoschools/backend/internal/modules/academic"
	coursemodule "morfoschools/backend/internal/modules/courses"
	identitymodule "morfoschools/backend/internal/modules/identity"
	peoplemodule "morfoschools/backend/internal/modules/people"
	programmodule "morfoschools/backend/internal/modules/programs"
	subjectsmodule "morfoschools/backend/internal/modules/subjects"
	tenancymodule "morfoschools/backend/internal/modules/tenancy"
	"morfoschools/backend/internal/platform/storage"
)

// From academic_years_routes.go
func (a *App) registerAcademicYearRoutes(mux *http.ServeMux) {
	academicmodule.NewHandler(academicmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) academicmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return academicmodule.AuthContext{}
			}
			return academicmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
		ValidateGradeLevel: func(ctx context.Context, tenantID, gradeLevel string) map[string]string {
			return tenancymodule.ValidateTenantGradeLevel(ctx, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, gradeLevel)
		},
	}).RegisterAcademicYearRoutes(mux)
}

// From class_sections_routes.go
func (a *App) registerClassSectionRoutes(mux *http.ServeMux) {
	academicmodule.NewHandler(academicmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) academicmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return academicmodule.AuthContext{}
			}
			return academicmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
		ValidateGradeLevel: func(ctx context.Context, tenantID, gradeLevel string) map[string]string {
			return tenancymodule.ValidateTenantGradeLevel(ctx, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, gradeLevel)
		},
	}).RegisterClassSectionRoutes(mux)
}

// From courses_routes.go
func (a *App) registerCourseRoutes(mux *http.ServeMux) {
	coursemodule.NewHandler(coursemodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) coursemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return coursemodule.AuthContext{}
			}
			return coursemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
	}).RegisterCourseRoutes(mux)
}

// From guardians_routes.go
func (a *App) registerGuardianRoutes(mux *http.ServeMux) {
	peoplemodule.NewHandler(peoplemodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) peoplemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return peoplemodule.AuthContext{}
			}
			return peoplemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
		UserIDForProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID string) (string, error) {
			return identitymodule.UserIDForProfile(ctx, e, table, profileID)
		},
		CascadeArchiveUserIfOrphan: func(ctx context.Context, e peoplemodule.DBExecer, userID string) (bool, error) {
			return identitymodule.CascadeArchiveUserIfOrphan(ctx, e, userID)
		},
		RestoreProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID, targetStatus string) error {
			return identitymodule.RestoreProfile(ctx, e, table, profileID, targetStatus)
		},
		RestoreUser: func(ctx context.Context, e peoplemodule.DBExecer, userID, overrideEmail string) (string, bool, error) {
			return identitymodule.RestoreUser(ctx, e, userID, overrideEmail)
		},
		HashPassword: hashPassword,
	}).RegisterGuardianRoutes(mux)
}

// From people_composite_routes.go
func (a *App) registerPeopleCompositeRoutes(mux *http.ServeMux) {
	h := peoplemodule.NewHandler(peoplemodule.Deps{
		DB: a.db, Logger: a.logger,
		RequirePermission: a.RequirePermission, RequireEffectiveTenant: a.RequireEffectiveTenant, RequireCSRF: a.RequireCSRF,
		AuthFromContext: func(r *http.Request) peoplemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return peoplemodule.AuthContext{}
			}
			return peoplemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
		UserIDForProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID string) (string, error) {
			return identitymodule.UserIDForProfile(ctx, e, table, profileID)
		},
		CascadeArchiveUserIfOrphan: func(ctx context.Context, e peoplemodule.DBExecer, userID string) (bool, error) {
			return identitymodule.CascadeArchiveUserIfOrphan(ctx, e, userID)
		},
		RestoreProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID, targetStatus string) error {
			return identitymodule.RestoreProfile(ctx, e, table, profileID, targetStatus)
		},
		RestoreUser: func(ctx context.Context, e peoplemodule.DBExecer, userID, overrideEmail string) (string, bool, error) {
			return identitymodule.RestoreUser(ctx, e, userID, overrideEmail)
		},
		HashPassword: hashPassword,
	})
	mux.HandleFunc("POST /api/v1/teachers/create-full", h.HandleCreateTeacherFull)
	mux.HandleFunc("POST /api/v1/students/create-full", h.HandleCreateStudentFull)
	mux.HandleFunc("POST /api/v1/staff/create-full", h.HandleCreateStaffFull)
}

// From programs_routes.go
func (a *App) registerProgramRoutes(mux *http.ServeMux) {
	programmodule.NewHandler(programmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) programmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return programmodule.AuthContext{}
			}
			return programmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
	}).RegisterProgramRoutes(mux)
}

// From staff_routes.go
func (a *App) registerStaffRoutes(mux *http.ServeMux) {
	peoplemodule.NewHandler(peoplemodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) peoplemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return peoplemodule.AuthContext{}
			}
			return peoplemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
		UserIDForProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID string) (string, error) {
			return identitymodule.UserIDForProfile(ctx, e, table, profileID)
		},
		CascadeArchiveUserIfOrphan: func(ctx context.Context, e peoplemodule.DBExecer, userID string) (bool, error) {
			return identitymodule.CascadeArchiveUserIfOrphan(ctx, e, userID)
		},
		RestoreProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID, targetStatus string) error {
			return identitymodule.RestoreProfile(ctx, e, table, profileID, targetStatus)
		},
		RestoreUser: func(ctx context.Context, e peoplemodule.DBExecer, userID, overrideEmail string) (string, bool, error) {
			return identitymodule.RestoreUser(ctx, e, userID, overrideEmail)
		},
	}).RegisterStaffRoutes(mux)
}

// From students_routes.go
func (a *App) registerStudentRoutes(mux *http.ServeMux) {
	peoplemodule.NewHandler(peoplemodule.Deps{
		DB: a.db, Logger: a.logger,
		RequirePermission: a.RequirePermission, RequireEffectiveTenant: a.RequireEffectiveTenant, RequireCSRF: a.RequireCSRF,
		AuthFromContext: func(r *http.Request) peoplemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return peoplemodule.AuthContext{}
			}
			return peoplemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
		UserIDForProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID string) (string, error) {
			return identitymodule.UserIDForProfile(ctx, e, table, profileID)
		},
		CascadeArchiveUserIfOrphan: func(ctx context.Context, e peoplemodule.DBExecer, userID string) (bool, error) {
			return identitymodule.CascadeArchiveUserIfOrphan(ctx, e, userID)
		},
		RestoreProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID, targetStatus string) error {
			return identitymodule.RestoreProfile(ctx, e, table, profileID, targetStatus)
		},
		RestoreUser: func(ctx context.Context, e peoplemodule.DBExecer, userID, overrideEmail string) (string, bool, error) {
			return identitymodule.RestoreUser(ctx, e, userID, overrideEmail)
		},
		HashPassword: hashPassword,
	}).RegisterStudentRoutes(mux)
}

// From subjects_routes.go
func (a *App) registerSubjectRoutes(mux *http.ServeMux) {
	subjectsmodule.NewHandler(subjectsmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) subjectsmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return subjectsmodule.AuthContext{}
			}
			return subjectsmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
	}).RegisterRoutes(mux)
}

// From teachers_routes.go
func (a *App) registerTeacherRoutes(mux *http.ServeMux) {
	peoplemodule.NewHandler(peoplemodule.Deps{
		DB: a.db, Logger: a.logger,
		RequirePermission: a.RequirePermission, RequireEffectiveTenant: a.RequireEffectiveTenant, RequireCSRF: a.RequireCSRF,
		AuthFromContext: func(r *http.Request) peoplemodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return peoplemodule.AuthContext{}
			}
			return peoplemodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
		UserIDForProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID string) (string, error) {
			return identitymodule.UserIDForProfile(ctx, e, table, profileID)
		},
		CascadeArchiveUserIfOrphan: func(ctx context.Context, e peoplemodule.DBExecer, userID string) (bool, error) {
			return identitymodule.CascadeArchiveUserIfOrphan(ctx, e, userID)
		},
		RestoreProfile: func(ctx context.Context, e peoplemodule.DBExecer, table, profileID, targetStatus string) error {
			return identitymodule.RestoreProfile(ctx, e, table, profileID, targetStatus)
		},
		RestoreUser: func(ctx context.Context, e peoplemodule.DBExecer, userID, overrideEmail string) (string, bool, error) {
			return identitymodule.RestoreUser(ctx, e, userID, overrideEmail)
		},
		HashPassword: hashPassword,
	}).RegisterTeacherRoutes(mux)
}

// From teacher_subjects_routes.go
func (a *App) registerTeacherSubjectRoutes(mux *http.ServeMux) {
	academicmodule.NewHandler(academicmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		AuthFromContext: func(r *http.Request) academicmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return academicmodule.AuthContext{}
			}
			return academicmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
		ValidateGradeLevel: func(ctx context.Context, tenantID, gradeLevel string) map[string]string {
			return tenancymodule.ValidateTenantGradeLevel(ctx, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, gradeLevel)
		},
	}).RegisterTeacherSubjectRoutes(mux)
}

// From tenants_routes.go
func (a *App) registerTenantRoutes(mux *http.ServeMux) {
	tenancymodule.NewHandler(tenancymodule.Deps{
		DB: a.db, Logger: a.logger,
		RequirePermission: a.RequirePermission, RequireCSRF: a.RequireCSRF,
		AuthFromContext: func(r *http.Request) tenancymodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return tenancymodule.AuthContext{}
			}
			return tenancymodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
		UploadTenantLogo: func(ctx context.Context, key, contentType string, body io.Reader) (string, error) {
			return a.uploadTenantLogo(ctx, key, contentType, body)
		},
		TenantLogoObjectKey:    storage.TenantLogoObjectKey,
		AllowedLogoContentType: storage.AllowedLogoContentType,
	}).RegisterTenantRoutes(mux)
}

func (a *App) uploadTenantLogo(ctx context.Context, key, contentType string, body io.Reader) (string, error) {
	return storage.UploadTenantLogoToR2(ctx, storage.R2Config{
		Endpoint:  a.cfg.R2Endpoint,
		AccessKey: a.cfg.R2AccessKey,
		SecretKey: a.cfg.R2SecretKey,
		Bucket:    a.cfg.R2Bucket,
		PublicURL: a.cfg.R2PublicURL,
	}, key, contentType, body)
}

func (a *App) registerCurriculumCPRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/curriculum/cp-references", a.handleListCPReferences)
	mux.HandleFunc("GET /api/v1/curriculum/cp-references/{id}", a.handleGetCPReference)
	mux.HandleFunc("POST /api/v1/curriculum/cp-references", a.handleCreateCPReference)
	mux.HandleFunc("PATCH /api/v1/curriculum/cp-references/{id}", a.handleUpdateCPReference)
	mux.HandleFunc("POST /api/v1/curriculum/cp-references/{id}/elements", a.handleCreateCPElement)
	mux.HandleFunc("PATCH /api/v1/curriculum/cp-elements/{id}", a.handleUpdateCPElement)
	mux.HandleFunc("DELETE /api/v1/curriculum/cp-elements/{id}", a.handleDeleteCPElement)
	mux.HandleFunc("POST /api/v1/curriculum/cp-references/seed", a.handleSeedCPReference)
}

func (a *App) handleListCPReferences(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "academic:read") {
		return
	}
	p := httpx.ParsePagination(r)
	items, total, err := curriculummodule.ListCPReferences(r.Context(), a.db, curriculummodule.ListCPReferencesFilter{
		Search: strings.TrimSpace(httpx.QueryString(r, "search", "")),
		Level:  strings.TrimSpace(httpx.QueryString(r, "level", "")),
		Phases: strings.Split(httpx.QueryString(r, "phase", ""), ","),
		Limit:  p.PageSize,
		Offset: p.Offset,
	})
	if err != nil {
		a.logger.Error("list cp references failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "cp_lookup_failed", "Could not load CP references", r)
		return
	}
	writeJSON(w, http.StatusOK, httpx.NewPaginatedResponse(items, p, total))
}

func (a *App) handleGetCPReference(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "academic:read") {
		return
	}
	ref, ok := a.loadCPReference(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, ref)
}

func (a *App) requirePlatformCPWrite(w http.ResponseWriter, r *http.Request) bool {
	if !a.RequireCSRF(w, r) {
		return false
	}
	auth := AuthFromContext(r.Context())
	if auth == nil {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthenticated", "Not authenticated", r)
		return false
	}
	if auth.IsPlatformAdmin || hasAnyRole(auth, "master_admin", "platform_admin") {
		return true
	}
	writeErrorJSON(w, http.StatusForbidden, "forbidden", "Only platform admins can modify official CP master data", r)
	return false
}

func hasAnyRole(auth *AuthContext, roles ...string) bool {
	if auth == nil {
		return false
	}
	for _, have := range auth.Roles {
		for _, want := range roles {
			if have == want {
				return true
			}
		}
	}
	return false
}

func (a *App) handleCreateCPReference(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	var req struct {
		LevelCode, LevelName, SubjectCode, SubjectName, Phase, GeneralCP, SourceURL string
		Elements                                                                    []struct {
			Name, Content string `json:",omitempty"`
		}
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	elements := make([]curriculummodule.SaveCPReferenceElement, 0, len(req.Elements))
	for i, el := range req.Elements {
		elements = append(elements, curriculummodule.SaveCPReferenceElement{Name: el.Name, Content: el.Content, SortOrder: i + 1})
	}
	refID, fields, err := curriculummodule.SaveValidatedCPReferenceWithElements(r.Context(), a.db, curriculummodule.SaveCPReferenceCommand{
		Reference: curriculummodule.UpsertCPReferenceCommand{LevelCode: req.LevelCode, LevelName: req.LevelName, SubjectCode: req.SubjectCode, SubjectName: req.SubjectName, Phase: req.Phase, GeneralCP: req.GeneralCP, SourceName: curriculummodule.CPSourceName, SourceURL: req.SourceURL},
		Elements:  elements,
	})
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}
	if err != nil {
		a.logger.Error("create cp reference failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create CP reference", r)
		return
	}
	a.audit(r.Context(), nil, AuthFromContext(r.Context()).UserID, "curriculum_cp.create", "curriculum_cp_reference", refID, r)
	ref, _ := a.loadCPReference(w, r, refID)
	writeJSON(w, http.StatusCreated, ref)
}

func (a *App) handleUpdateCPReference(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	id := r.PathValue("id")
	var req struct {
		SubjectName, GeneralCP, Status *string `json:",omitempty"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if req.Status != nil && *req.Status != "active" && *req.Status != "archived" {
		writeValidationError(w, map[string]string{"status": "Must be active or archived"}, r)
		return
	}
	n, err := curriculummodule.UpdateCPReference(r.Context(), a.db, id, req.SubjectName, req.GeneralCP, req.Status)
	if err != nil {
		a.logger.Error("update cp reference failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update CP reference", r)
		return
	}
	if n == 0 {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "CP reference not found", r)
		return
	}
	a.audit(r.Context(), nil, AuthFromContext(r.Context()).UserID, "curriculum_cp.update", "curriculum_cp_reference", id, r)
	ref, _ := a.loadCPReference(w, r, id)
	writeJSON(w, http.StatusOK, ref)
}

func (a *App) handleCreateCPElement(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	var req struct {
		Name, Content string
		SortOrder     int
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	id, fields, err := curriculummodule.SaveCPElement(r.Context(), a.db, curriculummodule.SaveCPElementCommand{ReferenceID: r.PathValue("id"), Name: req.Name, Content: req.Content, SortOrder: req.SortOrder})
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}
	if err != nil {
		a.logger.Error("create cp element failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create CP element", r)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id})
}

func (a *App) handleUpdateCPElement(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	var req struct {
		Name, Content *string
		SortOrder     *int
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	n, err := curriculummodule.UpdateCPElement(r.Context(), a.db, r.PathValue("id"), req.Name, req.Content, req.SortOrder)
	if err != nil {
		a.logger.Error("update cp element failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update CP element", r)
		return
	}
	if n == 0 {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "CP element not found", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": r.PathValue("id"), "status": "updated"})
}

func (a *App) handleDeleteCPElement(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	n, err := curriculummodule.DeleteCPElement(r.Context(), a.db, r.PathValue("id"))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed", "Could not delete CP element", r)
		return
	}
	if n == 0 {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "CP element not found", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "deleted"})
}

func (a *App) handleSeedCPReference(w http.ResponseWriter, r *http.Request) {
	if !a.requirePlatformCPWrite(w, r) {
		return
	}
	var req struct{ LevelCode, SubjectCode, Phase string }
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	ref, fields, err := curriculummodule.SeedKemendikCPReference(r.Context(), a.db, http.DefaultClient, req.LevelCode, req.SubjectCode, req.Phase)
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}
	if err != nil {
		a.logger.Error("seed cp reference failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "seed_failed", "Could not seed CP reference from Kemendikdasmen", r)
		return
	}
	a.audit(r.Context(), nil, AuthFromContext(r.Context()).UserID, "curriculum_cp.seed", "curriculum_cp_reference", ref.ID, r)
	writeJSON(w, http.StatusOK, ref)
}

func (a *App) loadCPReference(w http.ResponseWriter, r *http.Request, id string) (curriculummodule.CPReferenceRow, bool) {
	row, err := curriculummodule.LoadCPReference(r.Context(), a.db, id)
	if err == sql.ErrNoRows {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "CP reference not found", r)
		return row, false
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "cp_lookup_failed", "Could not load CP reference", r)
		return row, false
	}
	return row, true
}

// Exams: list, create, edit, archive, restore, publish.
//
// RBAC:
//
//	exams:read   for list/get
//	exams:write  for create/update/archive/publish
//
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

func (a *App) handleCreateExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateExam(w, r)
}

func (a *App) handleListExams(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListExams(w, r)
}

func (a *App) handleGetExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetExam(w, r)
}

func (a *App) handleUpdateExam(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateExam(w, r)
}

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

func (a *App) registerExamQuestionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/exams/{id}/questions", a.handleListQuestions)
	mux.HandleFunc("POST /api/v1/exams/{id}/questions", a.handleCreateQuestion)
	mux.HandleFunc("POST /api/v1/exams/{id}/questions/from-slot", a.handleCreateQuestionFromSlot)
	mux.HandleFunc("GET /api/v1/questions/{questionId}", a.handleGetQuestion)
	mux.HandleFunc("PATCH /api/v1/questions/{questionId}", a.handleUpdateQuestion)
	mux.HandleFunc("DELETE /api/v1/questions/{questionId}", a.handleDeleteQuestion)
	mux.HandleFunc("POST /api/v1/questions/{questionId}/options", a.handleCreateOption)
	mux.HandleFunc("PATCH /api/v1/options/{optionId}", a.handleUpdateOption)
	mux.HandleFunc("DELETE /api/v1/options/{optionId}", a.handleDeleteOption)
}

// --- List ---

// From questions_read_handlers.go
func (a *App) handleListQuestions(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListQuestions(w, r)
}

func (a *App) handleGetQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleGetQuestion(w, r)
}

// From questions_delete_handler.go
func (a *App) handleDeleteQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteQuestion(w, r)
}

// --- Options CRUD ---

// From question_options_handlers.go
func (a *App) handleCreateOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateOption(w, r)
}

func (a *App) handleUpdateOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateOption(w, r)
}

func (a *App) handleDeleteOption(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteOption(w, r)
}

// From questions_create_from_slot_handler.go
func (a *App) handleCreateQuestionFromSlot(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateQuestionFromSlot(w, r)
}

// From question_moves.go
func (a *App) registerQuestionMoveRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/exams/{id}/questions/move", a.handleMoveQuestion)
	mux.HandleFunc("GET /api/v1/exams/{id}/groups", a.handleListExamGroups)
	mux.HandleFunc("POST /api/v1/exams/{id}/groups", a.handleCreateQuestionGroup)
	mux.HandleFunc("PATCH /api/v1/groups/{groupId}", a.handleUpdateQuestionGroup)
	mux.HandleFunc("DELETE /api/v1/groups/{groupId}", a.handleDeleteQuestionGroup)
}

func (a *App) handleListExamGroups(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleListExamGroups(w, r)
}

func (a *App) handleMoveQuestion(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleMoveQuestion(w, r)
}

func (a *App) handleCreateQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleCreateQuestionGroup(w, r)
}

func (a *App) handleUpdateQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleUpdateQuestionGroup(w, r)
}

func (a *App) handleDeleteQuestionGroup(w http.ResponseWriter, r *http.Request) {
	examsmodule.NewHandler(a.examModuleDeps()).HandleDeleteQuestionGroup(w, r)
}

func (a *App) examModuleDeps() examsmodule.Deps {
	return examsmodule.Deps{
		DB:                     a.db,
		Logger:                 a.logger,
		RequirePermission:      a.RequirePermission,
		RequireEffectiveTenant: a.RequireEffectiveTenant,
		RequireCSRF:            a.RequireCSRF,
		RequireExamAccess: func(w http.ResponseWriter, r *http.Request, examID string, action examsmodule.ExamAction) bool {
			return a.requireExamAccess(w, r, examID, action)
		},
		ValidateGradeLevel: func(r *http.Request, tenantID string, gradeLevel string) map[string]string {
			return tenancymodule.ValidateTenantGradeLevel(r.Context(), func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
				return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
			}, tenantID, gradeLevel)
		},
		ValidateGroupForExam: func(ctx context.Context, tenantID, examID, groupID string) map[string]string {
			return examsmodule.ValidateGroupForExam(ctx, a.db, tenantID, examID, groupID)
		},
		ValidateStimulusForExam: func(ctx context.Context, tenantID, examID, stimulusID string) map[string]string {
			return examsmodule.ValidateStimulusForExam(ctx, a.db, tenantID, examID, stimulusID)
		},
		ValidateSlotForExam: func(ctx context.Context, tenantID, examID, slotID string, forceLink bool, excludeQuestionID string) map[string]string {
			return examsmodule.ValidateSlotForExam(ctx, a.db, tenantID, examID, slotID, forceLink, excludeQuestionID)
		},
		HashContent:              questionsdomain.HashContent,
		NormalizeQuestionContent: questionsdomain.NormalizeQuestionContent,
		NextSectionPosition:      examsmodule.NextSectionPosition,
		IsAdminOverrideRole: func(auth examsmodule.AuthContext) bool {
			return collabdomain.IsAdminOverrideRole(false, auth.Roles)
		},
		AuthFromContext: func(r *http.Request) examsmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return examsmodule.AuthContext{}
			}
			return examsmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}
		},
		ReadJSON: readJSON,
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON:       writeJSON,
		WriteError:      writeErrorJSON,
		WriteValidation: writeValidationError,
	}
}

// From exam_sections_routes.go
func (a *App) registerExamSectionRoutes(mux *http.ServeMux) {
	examsmodule.NewHandler(examsmodule.Deps{
		DB: a.db, Logger: a.logger,
		RequirePermission: a.RequirePermission, RequireEffectiveTenant: a.RequireEffectiveTenant, RequireCSRF: a.RequireCSRF,
		RequireExamAccess: func(w http.ResponseWriter, r *http.Request, examID string, action examsmodule.ExamAction) bool {
			return a.requireExamAccess(w, r, examID, action)
		},
		AuthFromContext: func(r *http.Request) examsmodule.AuthContext {
			auth := AuthFromContext(r.Context())
			if auth == nil {
				return examsmodule.AuthContext{}
			}
			return examsmodule.AuthContext{UserID: auth.UserID}
		},
		Audit: func(r *http.Request, tenantID *string, userID, action, resourceType, resourceID string) {
			a.audit(r.Context(), tenantID, userID, action, resourceType, resourceID, r)
		},
		WriteJSON: writeJSON, WriteError: writeErrorJSON, WriteValidation: writeValidationError,
	}).RegisterExamSectionRoutes(mux)
}

// From stimuli_routes.go
func (a *App) registerStimuliRoutes(mux *http.ServeMux) {
	examsmodule.NewHandler(a.examModuleDeps()).RegisterStimuliRoutes(mux)
}

// From exam_curriculum_context.go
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
		writeErrorJSON(w, http.StatusInternalServerError, examsmodule.CurriculumContextErrorCode(), examsmodule.CurriculumContextErrorMessage(), r)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) ensureExamCurriculumContext(ctx context.Context, tenantID, examID string) (examsmodule.CurriculumContextResponse, error) {
	return examsmodule.EnsureCurriculumContextWithClient(ctx, a.db, a.db, http.DefaultClient, tenantID, examID)
}

func (a *App) registerUserRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/users", a.handleListUsers)
	mux.HandleFunc("POST /api/v1/users", a.handleCreateUser)
	mux.HandleFunc("PATCH /api/v1/users/{id}", a.handleUpdateUser)
	mux.HandleFunc("PATCH /api/v1/users/{id}/archive", a.handleArchiveUser)
	mux.HandleFunc("PATCH /api/v1/users/{id}/restore", a.handleRestoreUser)
}

// --- List Users ---

func (a *App) handleListUsers(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:read") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")
	roleFilter := httpx.QueryString(r, "role", "")

	users, total, err := identitymodule.ListUsers(r.Context(), a.db, tenantID, identitymodule.UserListFilter{Search: search, Status: status, Role: roleFilter, Limit: p.PageSize, Offset: p.Offset})
	if err != nil {
		a.logger.Error("list users failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "users_lookup_failed", "Could not load users", r)
		return
	}

	writeJSON(w, http.StatusOK, httpx.NewPaginatedResponse(users, p, total))
}

// --- Create User ---

func (a *App) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var req struct {
		Email       string `json:"email"`
		DisplayName string `json:"displayName"`
		Password    string `json:"password"`
		RoleSlug    string `json:"roleSlug"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	// Validate
	fields := map[string]string{}
	if req.Email == "" {
		fields["email"] = "Email is required"
	}
	if req.DisplayName == "" {
		fields["displayName"] = "Display name is required"
	}
	if req.Password == "" {
		fields["password"] = "Password is required"
	}
	if len(req.Password) > 0 && len(req.Password) < 6 {
		fields["password"] = "Password must be at least 6 characters"
	}
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}

	if req.RoleSlug == "" {
		req.RoleSlug = "school_admin"
	}

	// Check email uniqueness
	exists, _ := identitymodule.UserExistsByEmail(r.Context(), a.db, req.Email)
	if exists {
		writeValidationError(w, map[string]string{"email": "Email already in use"}, r)
		return
	}

	// Create user
	auth := AuthFromContext(r.Context())
	hash := hashPassword(req.Password)

	userID, err := identitymodule.CreateUser(r.Context(), a.db, identitymodule.CreateUserInput{TenantID: tenantID, Email: req.Email, DisplayName: req.DisplayName, PasswordHash: hash, RoleSlug: req.RoleSlug})
	if err != nil {
		a.logger.Error("commit failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create user", r)
		return
	}

	// Audit
	a.audit(r.Context(), &tenantID, auth.UserID, "users.create", "user", userID, r)

	writeJSON(w, http.StatusCreated, map[string]any{
		"id":          userID,
		"email":       req.Email,
		"displayName": req.DisplayName,
		"status":      "active",
	})
}

// --- Update User ---

func (a *App) handleUpdateUser(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	userID := r.PathValue("id")
	if userID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "User ID is required", r)
		return
	}

	// Verify user belongs to tenant
	exists, _ := identitymodule.UserBelongsToTenant(r.Context(), a.db, tenantID, userID)
	if !exists {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "User not found", r)
		return
	}

	var req struct {
		DisplayName *string `json:"displayName"`
		Email       *string `json:"email"`
		Password    *string `json:"password"`
		Status      *string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	// Build update
	if req.Email != nil {
		email := strings.TrimSpace(*req.Email)
		if email == "" {
			writeValidationError(w, map[string]string{"email": "Email is required"}, r)
			return
		}
		// Check uniqueness
		emailTaken, _ := identitymodule.UserEmailTakenByOther(r.Context(), a.db, email, userID)
		if emailTaken {
			writeValidationError(w, map[string]string{"email": "Email already in use"}, r)
			return
		}
		req.Email = &email
	}
	var passwordHash *string
	if req.Password != nil {
		password := *req.Password
		if len(password) < 6 {
			writeValidationError(w, map[string]string{"password": "Password must be at least 6 characters"}, r)
			return
		}
		hash := hashPassword(password)
		passwordHash = &hash
	}
	if err := identitymodule.UpdateUser(r.Context(), a.db, identitymodule.UpdateUserInput{UserID: userID, Email: req.Email, DisplayName: req.DisplayName, PasswordHash: passwordHash, Status: req.Status}); err != nil {
		a.logger.Error("update user failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update user", r)
		return
	}

	// Audit
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID, "users.update", "user", userID, r)

	// Return updated user
	updated, _ := identitymodule.LoadUser(r.Context(), a.db, userID)

	writeJSON(w, http.StatusOK, map[string]any{
		"id":          userID,
		"email":       updated.Email,
		"displayName": updated.DisplayName,
		"status":      updated.Status,
	})
}

// --- Archive User ---

func (a *App) handleArchiveUser(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	userID := r.PathValue("id")
	if userID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "User ID is required", r)
		return
	}

	// Verify user belongs to tenant
	exists, _ := identitymodule.UserBelongsToTenant(r.Context(), a.db, tenantID, userID)
	if !exists {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "User not found", r)
		return
	}

	if err := identitymodule.ArchiveUserWithProfiles(r.Context(), a.db, userID); err != nil {
		a.logger.Error("archive user failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "archive_failed", "Could not archive user", r)
		return
	}

	// Audit
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID, "users.archive", "user", userID, r)

	writeJSON(w, http.StatusOK, map[string]any{"status": "archived"})
}

// --- Restore User ---

func (a *App) handleRestoreUser(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	userID := r.PathValue("id")
	if userID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "User ID is required", r)
		return
	}

	// Verify user belongs to tenant
	exists, _ := identitymodule.UserBelongsToTenant(r.Context(), a.db, tenantID, userID)
	if !exists {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "User not found", r)
		return
	}

	// Optional admin override when the original email is already taken by
	// somebody else (e.g. school re-issued it after archive).
	var req struct {
		Email *string `json:"email"`
	}
	_ = readJSON(r, &req)
	override := ""
	if req.Email != nil {
		override = strings.TrimSpace(*req.Email)
	}

	resolved, taken, err := identitymodule.RestoreUser(r.Context(), a.db, userID, override)
	if err != nil {
		a.logger.Error("restore user failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "restore_failed", "Could not restore user", r)
		return
	}
	if taken {
		writeValidationError(w, map[string]string{
			"email": "Email " + resolved + " is already in use. Provide a different email to restore this user.",
		}, r)
		return
	}

	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID, "users.restore", "user", userID, r)

	writeJSON(w, http.StatusOK, map[string]any{
		"id":     userID,
		"status": "active",
		"email":  resolved,
	})
}

// --- Helpers ---

func (a *App) registerRoleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/roles", a.handleListRoles)
}

func (a *App) handleListRoles(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "users:read") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	roles, err := identitymodule.ListRoles(r.Context(), a.db, tenantID)
	if err != nil {
		a.logger.Error("list roles failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "roles_lookup_failed", "Could not load roles", r)
		return
	}

	if roles == nil {
		roles = []identitymodule.RoleRow{}
	}

	writeJSON(w, http.StatusOK, map[string]any{"data": roles})
}

func (a *App) registerCollaboratorRoutes(mux *http.ServeMux) {
	// Exams
	mux.HandleFunc("GET /api/v1/exams/{id}/collaborators",
		a.handleListExamCollaborators)
	mux.HandleFunc("POST /api/v1/exams/{id}/collaborators",
		a.handleInviteExamCollaborator)
	mux.HandleFunc("PATCH /api/v1/exam-collaborators/{collabId}",
		a.handleUpdateExamCollaborator)
	mux.HandleFunc("DELETE /api/v1/exam-collaborators/{collabId}",
		a.handleRemoveExamCollaborator)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/transfer-ownership",
		a.handleTransferExamOwnership)

	// Courses
	mux.HandleFunc("GET /api/v1/courses/{id}/collaborators",
		a.handleListCourseCollaborators)
	mux.HandleFunc("POST /api/v1/courses/{id}/collaborators",
		a.handleInviteCourseCollaborator)
	mux.HandleFunc("PATCH /api/v1/course-collaborators/{collabId}",
		a.handleUpdateCourseCollaborator)
	mux.HandleFunc("DELETE /api/v1/course-collaborators/{collabId}",
		a.handleRemoveCourseCollaborator)
	mux.HandleFunc("PATCH /api/v1/courses/{id}/transfer-ownership",
		a.handleTransferCourseOwnership)

	// Blueprint templates
	mux.HandleFunc("GET /api/v1/blueprint-templates/{id}/collaborators",
		a.handleListBlueprintCollaborators)
	mux.HandleFunc("POST /api/v1/blueprint-templates/{id}/collaborators",
		a.handleInviteBlueprintCollaborator)
	mux.HandleFunc("PATCH /api/v1/blueprint-template-collaborators/{collabId}",
		a.handleUpdateBlueprintCollaborator)
	mux.HandleFunc("DELETE /api/v1/blueprint-template-collaborators/{collabId}",
		a.handleRemoveBlueprintCollaborator)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/transfer-ownership",
		a.handleTransferBlueprintOwnership)
}

// resourceSpec captures the bits that differ between exam / course /
// blueprint collaboration. Everything else is shared.
type resourceSpec struct {
	label                 string // user-facing noun
	parentTable           string // exams, courses, blueprint_templates
	collabTable           string // exam_collaborators, ...
	parentFKColumn        string // exam_id, course_id, template_id
	auditPrefix           string // "exams", "courses", "blueprint_templates"
	requireAccess         func(w http.ResponseWriter, r *http.Request, parentID string, action collabdomain.AccessAction) bool
	moduleSpec            collabmodule.ResourceSpec
	resolveAccessByCollab func(ctx context.Context, collabID string) (parentID string, tenantID string, err error)
}

func (a *App) examSpec() resourceSpec {
	return resourceSpec{
		label:          "exam",
		parentTable:    "exams",
		collabTable:    "exam_collaborators",
		parentFKColumn: "exam_id",
		auditPrefix:    "exams",
		requireAccess:  a.requireExamAccess,
		moduleSpec:     collabmodule.ResourceSpec{ParentTable: "exams", CollabTable: "exam_collaborators", ParentFKColumn: "exam_id"},
		resolveAccessByCollab: func(ctx context.Context, collabID string) (string, string, error) {
			return collabmodule.ResolveCollaboratorParent(ctx, a.db, collabmodule.ResourceSpec{ParentTable: "exams", CollabTable: "exam_collaborators", ParentFKColumn: "exam_id"}, collabID)
		},
	}
}

func (a *App) courseSpec() resourceSpec {
	return resourceSpec{
		label:          "course",
		parentTable:    "courses",
		collabTable:    "course_collaborators",
		parentFKColumn: "course_id",
		auditPrefix:    "courses",
		requireAccess:  a.requireCourseAccess,
		moduleSpec:     collabmodule.ResourceSpec{ParentTable: "courses", CollabTable: "course_collaborators", ParentFKColumn: "course_id"},
		resolveAccessByCollab: func(ctx context.Context, collabID string) (string, string, error) {
			return collabmodule.ResolveCollaboratorParent(ctx, a.db, collabmodule.ResourceSpec{ParentTable: "courses", CollabTable: "course_collaborators", ParentFKColumn: "course_id"}, collabID)
		},
	}
}

func (a *App) blueprintSpec() resourceSpec {
	return resourceSpec{
		label:          "blueprint template",
		parentTable:    "blueprint_templates",
		collabTable:    "blueprint_template_collaborators",
		parentFKColumn: "template_id",
		auditPrefix:    "blueprint_templates",
		requireAccess:  a.requireBlueprintAccess,
		moduleSpec:     collabmodule.ResourceSpec{ParentTable: "blueprint_templates", CollabTable: "blueprint_template_collaborators", ParentFKColumn: "template_id"},
		resolveAccessByCollab: func(ctx context.Context, collabID string) (string, string, error) {
			return collabmodule.ResolveCollaboratorParent(ctx, a.db, collabmodule.ResourceSpec{ParentTable: "blueprint_templates", CollabTable: "blueprint_template_collaborators", ParentFKColumn: "template_id"}, collabID)
		},
	}
}

// --- Generic implementations ---

func (a *App) listCollaborators(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	parentID := r.PathValue("id")
	if parentID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Resource ID is required", r)
		return
	}
	if !spec.requireAccess(w, r, parentID, ActionRead) {
		return
	}

	list, err := collabmodule.ListCollaborators(r.Context(), a.db, spec.moduleSpec, parentID)
	if err != nil {
		a.logger.Error("list collaborators failed", "error", err, "label", spec.label)
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load collaborators", r)
		return
	}
	collabs := list.Collaborators

	// Frontend ShareDialog reads { owner, collaborators } directly. We
	// also keep `data` (legacy) so older callers keep working until
	// they migrate.
	var ownerJSON any
	if list.Owner != nil {
		ownerJSON = map[string]any{
			"id":          list.Owner.ID,
			"userId":      list.Owner.UserID,
			"displayName": list.Owner.DisplayName,
			"email":       list.Owner.Email,
			"role":        "owner",
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"owner":         ownerJSON,
		"collaborators": collabs,
		"data":          collabs,
	})
}

func (a *App) inviteCollaborator(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	parentID := r.PathValue("id")
	if parentID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Resource ID is required", r)
		return
	}
	if !spec.requireAccess(w, r, parentID, ActionManage) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	var req struct {
		UserID string `json:"userId"`
		Role   string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.UserID = strings.TrimSpace(req.UserID)
	req.Role = strings.TrimSpace(req.Role)
	fields := map[string]string{}
	if req.UserID == "" {
		fields["userId"] = "userId is required"
	}
	if req.Role != "editor" && req.Role != "viewer" {
		fields["role"] = "role must be 'editor' or 'viewer'"
	}
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}

	// Verify the invitee belongs to the same tenant
	inTenant, _ := collabmodule.IsUserActiveTenantMember(r.Context(), a.db, tenantID, req.UserID)
	if !inTenant {
		writeValidationError(w, map[string]string{
			"userId": "User is not a member of this tenant",
		}, r)
		return
	}

	// Cannot invite the owner — they already have full access
	ownerID, _ := collabmodule.LoadOwnerID(r.Context(), a.db, spec.moduleSpec, parentID)
	if ownerID == req.UserID {
		writeValidationError(w, map[string]string{
			"userId": "User is already the owner of this resource",
		}, r)
		return
	}

	auth := AuthFromContext(r.Context())
	id, err := collabmodule.InviteCollaborator(r.Context(), a.db, spec.moduleSpec, collabmodule.InviteCollaboratorInput{TenantID: tenantID, ParentID: parentID, UserID: req.UserID, Role: req.Role, InvitedBy: auth.UserID})
	if err != nil {
		a.logger.Error("invite collaborator failed", "error", err, "label", spec.label)
		writeErrorJSON(w, http.StatusInternalServerError, "invite_failed",
			"Could not invite collaborator", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID,
		spec.auditPrefix+".collaborator_invited", spec.label, parentID, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "role": req.Role})
}

func (a *App) updateCollaborator(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	collabID := r.PathValue("collabId")
	if collabID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Collaborator ID is required", r)
		return
	}
	parentID, _, err := spec.resolveAccessByCollab(r.Context(), collabID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Collaborator not found", r)
		return
	}
	// Updating a role is a manage action
	if !spec.requireAccess(w, r, parentID, ActionManage) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var req struct {
		Role string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if req.Role != "editor" && req.Role != "viewer" {
		writeValidationError(w, map[string]string{"role": "role must be 'editor' or 'viewer'"}, r)
		return
	}
	if err := collabmodule.UpdateCollaboratorRole(r.Context(), a.db, spec.moduleSpec, collabID, req.Role); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update collaborator", r)
		return
	}

	auth := AuthFromContext(r.Context())
	tenantID := a.RequireEffectiveTenant(w, r)
	a.audit(r.Context(), &tenantID, auth.UserID,
		spec.auditPrefix+".collaborator_role_changed", spec.label, parentID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": collabID, "role": req.Role})
}

// removeCollaborator handles two distinct cases:
//
//  1. Manage actor removes someone (anyone but the owner)
//  2. The collaborator removes themselves ("leave"). This is allowed
//     even without manage permission — leaving is always self-permitted.
//
// Owner cannot be removed via this path; they must transfer ownership
// first. There's no row in the collaborators table for the owner, so
// this case never arises naturally.
func (a *App) removeCollaborator(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	collabID := r.PathValue("collabId")
	if collabID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Collaborator ID is required", r)
		return
	}
	parentID, tenantID, err := spec.resolveAccessByCollab(r.Context(), collabID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Collaborator not found", r)
		return
	}

	auth := AuthFromContext(r.Context())
	// Determine if this is a self-leave or an admin removal
	collabUserID, _ := collabmodule.LoadCollaboratorUserID(r.Context(), a.db, spec.moduleSpec, collabID)

	isSelfLeave := collabUserID == auth.UserID
	if !isSelfLeave {
		if !spec.requireAccess(w, r, parentID, ActionManage) {
			return
		}
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	removed, err := collabmodule.RemoveCollaborator(r.Context(), a.db, spec.moduleSpec, collabID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "remove_failed",
			"Could not remove collaborator", r)
		return
	}
	if !removed {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Collaborator not found", r)
		return
	}

	auditAction := spec.auditPrefix + ".collaborator_removed"
	if isSelfLeave {
		auditAction = spec.auditPrefix + ".collaborator_left"
	}
	a.audit(r.Context(), &tenantID, auth.UserID, auditAction, spec.label, parentID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": collabID, "status": "removed"})
}

// transferOwnership atomically reassigns ownership to a new user. The
// old owner is automatically demoted to `editor` so they don't lose
// access entirely (per ADR-0009 anti-self-lockout). Tenant admin can
// also force-transfer (e.g. teacher resignation).
//
// In one transaction:
//  1. Verify caller is current owner OR tenant admin
//  2. Verify newOwner is in the same tenant
//  3. UPDATE parent_table SET owner_user_id = newOwner
//  4. DELETE FROM collab_table WHERE user_id = newOwner  (was collaborator → no longer needed)
//  5. INSERT INTO collab_table for old owner as editor (skip if old owner == new owner)
//  6. Audit
func (a *App) transferOwnership(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	parentID := r.PathValue("id")
	if parentID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Resource ID is required", r)
		return
	}
	// We use ActionManage since only the owner (or admin) can transfer.
	// The require* helper already enforces this.
	if !spec.requireAccess(w, r, parentID, ActionManage) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	var req struct {
		NewOwnerID string `json:"newOwnerId"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.NewOwnerID = strings.TrimSpace(req.NewOwnerID)
	if req.NewOwnerID == "" {
		writeValidationError(w, map[string]string{"newOwnerId": "newOwnerId is required"}, r)
		return
	}

	// New owner must be in the same tenant
	inTenant, _ := collabmodule.IsUserActiveTenantMember(r.Context(), a.db, tenantID, req.NewOwnerID)
	if !inTenant {
		writeValidationError(w, map[string]string{
			"newOwnerId": "New owner is not a member of this tenant",
		}, r)
		return
	}

	auth := AuthFromContext(r.Context())
	oldOwnerID, changed, err := collabmodule.TransferOwnership(r.Context(), a.db, spec.moduleSpec, collabmodule.TransferOwnershipInput{TenantID: tenantID, ParentID: parentID, NewOwnerID: req.NewOwnerID, ActorUserID: auth.UserID})
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "transfer_failed",
			"Could not finalize transfer", r)
		return
	}
	if !changed {
		writeJSON(w, http.StatusOK, map[string]any{
			"id": parentID, "ownerId": oldOwnerID, "status": "no_change",
		})
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID,
		spec.auditPrefix+".ownership_transferred", spec.label, parentID, r)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":      parentID,
		"ownerId": req.NewOwnerID,
		"status":  "transferred",
	})
}

// --- Adapter handlers per resource type (thin wrappers) ---

func (a *App) handleListExamCollaborators(w http.ResponseWriter, r *http.Request) {
	a.listCollaborators(w, r, a.examSpec())
}
func (a *App) handleInviteExamCollaborator(w http.ResponseWriter, r *http.Request) {
	a.inviteCollaborator(w, r, a.examSpec())
}
func (a *App) handleUpdateExamCollaborator(w http.ResponseWriter, r *http.Request) {
	a.updateCollaborator(w, r, a.examSpec())
}
func (a *App) handleRemoveExamCollaborator(w http.ResponseWriter, r *http.Request) {
	a.removeCollaborator(w, r, a.examSpec())
}
func (a *App) handleTransferExamOwnership(w http.ResponseWriter, r *http.Request) {
	a.transferOwnership(w, r, a.examSpec())
}

func (a *App) handleListCourseCollaborators(w http.ResponseWriter, r *http.Request) {
	a.listCollaborators(w, r, a.courseSpec())
}
func (a *App) handleInviteCourseCollaborator(w http.ResponseWriter, r *http.Request) {
	a.inviteCollaborator(w, r, a.courseSpec())
}
func (a *App) handleUpdateCourseCollaborator(w http.ResponseWriter, r *http.Request) {
	a.updateCollaborator(w, r, a.courseSpec())
}
func (a *App) handleRemoveCourseCollaborator(w http.ResponseWriter, r *http.Request) {
	a.removeCollaborator(w, r, a.courseSpec())
}
func (a *App) handleTransferCourseOwnership(w http.ResponseWriter, r *http.Request) {
	a.transferOwnership(w, r, a.courseSpec())
}

func (a *App) handleListBlueprintCollaborators(w http.ResponseWriter, r *http.Request) {
	a.listCollaborators(w, r, a.blueprintSpec())
}
func (a *App) handleInviteBlueprintCollaborator(w http.ResponseWriter, r *http.Request) {
	a.inviteCollaborator(w, r, a.blueprintSpec())
}
func (a *App) handleUpdateBlueprintCollaborator(w http.ResponseWriter, r *http.Request) {
	a.updateCollaborator(w, r, a.blueprintSpec())
}
func (a *App) handleRemoveBlueprintCollaborator(w http.ResponseWriter, r *http.Request) {
	a.removeCollaborator(w, r, a.blueprintSpec())
}
func (a *App) handleTransferBlueprintOwnership(w http.ResponseWriter, r *http.Request) {
	a.transferOwnership(w, r, a.blueprintSpec())
}

const (
	ActionRead   = collabdomain.ActionRead
	ActionWrite  = collabdomain.ActionWrite
	ActionManage = collabdomain.ActionManage
	ActionDelete = collabdomain.ActionDelete
)

// CollabRole is the granted role on a resource.
const (
	RoleOwner           = collabdomain.RoleOwner
	RoleEditor          = collabdomain.RoleEditor
	RoleViewer          = collabdomain.RoleViewer
	RoleSubjectFallback = collabdomain.RoleSubjectFallback
	RoleAdmin           = collabdomain.RoleAdmin
	RoleNone            = collabdomain.RoleNone
)

// isTenantAdmin returns true when the auth context belongs to one of
// the tenant-wide admin roles. These actors override the collaborator
// model on every resource within their tenant. master_admin works
// across tenants; school_admin and academic_admin within their tenant.
func isTenantAdmin(auth *AuthContext) bool {
	if auth == nil {
		return false
	}
	return collabdomain.IsTenantAdmin(auth.Roles)
}

// ResourceAccess describes the highest-priority role the caller has on
// a given resource, plus a boolean per action it implies. Returned by
// the resolver functions and consumed by the require* helpers.
// roleAccess maps a role to its action set. Centralized here so the
// access matrix stays in one place.
func roleAccess(role collabdomain.Role) collabdomain.ResourceAccess {
	return collabdomain.RoleAccess(role)
}

// resolveExamAccess computes the highest-priority role the caller has
// on the given exam. Order: tenant admin > owner > editor > viewer >
// subject institutional fallback > none.
//
// Returns RoleNone if the resource is in a different tenant or does
// not exist; the caller maps that to 404.
func (a *App) resolveExamAccess(
	ctx context.Context, tenantID string, auth *AuthContext, examID string,
) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || examID == "" || auth == nil || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
	}

	return collabmodule.ResolveExamAccess(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, examID)
}

// resolveCourseAccess: same shape as exam, no subject fallback.
func (a *App) resolveCourseAccess(
	ctx context.Context, tenantID string, auth *AuthContext, courseID string,
) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || courseID == "" || auth == nil || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
	}
	return collabmodule.ResolveCourseAccess(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, courseID)
}

// resolveBlueprintAccess: blueprint_templates only. exam_blueprints
// inherit access from their parent exam — see resolveExamAccess.
func (a *App) resolveBlueprintAccess(
	ctx context.Context, tenantID string, auth *AuthContext, templateID string,
) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || templateID == "" || auth == nil || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
	}
	return collabmodule.ResolveBlueprintTemplateAccess(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, templateID)
}

// requireExamAccess gates a handler on the requested action against the
// caller's role on the exam. Writes a 404 (read failure) or 403 (write
// failure when reader-level access exists) on rejection — see ADR-0009
// for why the split.
//
// Returns true when the action is allowed.
func (a *App) requireExamAccess(
	w http.ResponseWriter, r *http.Request, examID string, action collabdomain.AccessAction,
) bool {
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return false
	}
	auth := AuthFromContext(r.Context())
	access, err := a.resolveExamAccess(r.Context(), tenantID, auth, examID)
	if err != nil {
		a.logger.Error("resolve exam access failed", "error", err, "examId", examID)
		writeErrorJSON(w, http.StatusInternalServerError, "access_check_failed",
			"Could not verify exam access", r)
		return false
	}
	return enforceAccess(w, r, access, action, "exam")
}

func (a *App) requireCourseAccess(
	w http.ResponseWriter, r *http.Request, courseID string, action collabdomain.AccessAction,
) bool {
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return false
	}
	auth := AuthFromContext(r.Context())
	access, err := a.resolveCourseAccess(r.Context(), tenantID, auth, courseID)
	if err != nil {
		a.logger.Error("resolve course access failed", "error", err, "courseId", courseID)
		writeErrorJSON(w, http.StatusInternalServerError, "access_check_failed",
			"Could not verify course access", r)
		return false
	}
	return enforceAccess(w, r, access, action, "course")
}

func (a *App) requireBlueprintAccess(
	w http.ResponseWriter, r *http.Request, templateID string, action collabdomain.AccessAction,
) bool {
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return false
	}
	auth := AuthFromContext(r.Context())
	access, err := a.resolveBlueprintAccess(r.Context(), tenantID, auth, templateID)
	if err != nil {
		a.logger.Error("resolve blueprint access failed", "error", err, "templateId", templateID)
		writeErrorJSON(w, http.StatusInternalServerError, "access_check_failed",
			"Could not verify blueprint access", r)
		return false
	}
	return enforceAccess(w, r, access, action, "blueprint")
}

// enforceAccess implements the 404-vs-403 split:
//
//   - No role at all → 404 (resource may exist in another tenant; do not leak).
//   - Has read but lacks the requested action → 403 (caller knows it
//     exists, surface the access shortfall so the AI bot can self-correct).
//   - Has the action → return true silently.
func enforceAccess(
	w http.ResponseWriter, r *http.Request,
	access collabdomain.ResourceAccess, action collabdomain.AccessAction, resourceLabel string,
) bool {
	if access.Allows(action) {
		return true
	}
	if access.CanRead {
		writeErrorJSON(w, http.StatusForbidden, "forbidden",
			fmt.Sprintf("You don't have %s access to this %s", action, resourceLabel), r)
		return false
	}
	writeErrorJSON(w, http.StatusNotFound, "not_found",
		fmt.Sprintf("%s not found", resourceLabel), r)
	return false
}

// canAccessExamReadBatch returns a map[examID]bool indicating which
// exams in `examIDs` the caller can read. Used by list endpoints to
// populate the `canAccess` field per ADR-0009 without doing N+1 round
// trips. Tenant admins always get all true.
func (a *App) canAccessExamReadBatch(
	ctx context.Context, tenantID string, auth *AuthContext, examIDs []string,
) map[string]bool {
	access := a.examAccessBatch(ctx, tenantID, auth, examIDs)
	out := make(map[string]bool, len(access))
	for id, acc := range access {
		out[id] = acc.CanRead
	}
	return out
}

func (a *App) examAccessBatch(
	ctx context.Context, tenantID string, auth *AuthContext, examIDs []string,
) map[string]collabdomain.ResourceAccess {
	out := make(map[string]collabdomain.ResourceAccess, len(examIDs))
	if len(examIDs) == 0 || auth == nil || auth.UserID == "" {
		return out
	}
	if isTenantAdmin(auth) {
		admin := roleAccess(RoleAdmin)
		for _, id := range examIDs {
			out[id] = admin
		}
		return out
	}
	access, err := collabmodule.ExamAccessBatch(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, examIDs)
	if err != nil {
		a.logger.Error("examAccessBatch query failed", "error", err)
		return out
	}
	return access
}

func ptrToString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (a *App) handleCreateQuestion(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	examID := r.PathValue("id")

	// Layered access check (ADR-0009). Replaces prior subject-only gate.
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	auth := AuthFromContext(r.Context())

	var req struct {
		SectionID       *string                      `json:"sectionId"`
		GroupID         *string                      `json:"groupId"`
		StimulusID      *string                      `json:"stimulusId"`
		QuestionType    string                       `json:"questionType"`
		Content         string                       `json:"content"`
		Explanation     string                       `json:"explanation"`
		CorrectAnswer   string                       `json:"correctAnswer"`
		Rubric          json.RawMessage              `json:"rubric"`
		Points          *float64                     `json:"points"`
		SortOrder       *int                         `json:"sortOrder"`
		ScoringMode     string                       `json:"scoringMode"`
		WrongPenaltyPct *float64                     `json:"wrongPenaltyPct"`
		ShuffleOpts     *bool                        `json:"shuffleOptionsOverride"`
		BlueprintSlotID *string                      `json:"blueprintSlotId"`
		ForceLink       bool                         `json:"forceLink"`
		Options         []examsmodule.QuestionOption `json:"options"`
		// Phase 9.8 — inline kisi-kisi metadata. When uses_kisi_kisi=true
		// and no slot is supplied we auto-create one carrying these
		// pedagogical fields. When a slot is supplied these are written
		// through to the slot row in the same transaction.
		CompetencyCode        *string `json:"competencyCode"`
		CompetencyDescription *string `json:"competencyDescription"`
		Materi                *string `json:"materi"`
		Indikator             *string `json:"indikator"`
		CognitiveLevel        *string `json:"cognitiveLevel"`
		Difficulty            *string `json:"difficulty"`
		CPElementID           *string `json:"cpElementId"`
		CapaianPembelajaran   *string `json:"capaianPembelajaran"`
		ElemenCP              *string `json:"elemenCp"`
		TujuanPembelajaran    *string `json:"tujuanPembelajaran"`
		MateriPokok           *string `json:"materiPokok"`
		Kelas                 *string `json:"kelas"`
		Semester              *string `json:"semester"`
		IndikatorSoal         *string `json:"indikatorSoal"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if errs := examsmodule.ValidateQuestionPayload(req.QuestionType, req.Content, req.ScoringMode, req.Options); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(slotPayload{
		CPElementID:         req.CPElementID,
		CapaianPembelajaran: req.CapaianPembelajaran,
		ElemenCP:            req.ElemenCP,
		TujuanPembelajaran:  req.TujuanPembelajaran,
		MateriPokok:         req.MateriPokok,
		Kelas:               req.Kelas,
		Semester:            req.Semester,
		IndikatorSoal:       req.IndikatorSoal,
		CognitiveLevel:      req.CognitiveLevel,
		Difficulty:          req.Difficulty,
		QuestionType:        &req.QuestionType,
		Points:              req.Points,
	})); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	// Section is mandatory (Phase 9.8). Fall back to the exam's first
	// section when the client does not specify one — belt-and-suspenders
	// for older clients that haven't migrated to the new canvas.
	if req.SectionID == nil || *req.SectionID == "" {
		fallback, err := examsmodule.FirstSectionID(r.Context(), a.db, tenantID, examID)
		if err != nil {
			writeValidationError(w, map[string]string{
				"sectionId": "Exam has no sections; create one before adding questions",
			}, r)
			return
		}
		req.SectionID = &fallback
	}
	// Validate the section actually belongs to this exam (and tenant).
	if errs := examsmodule.ValidateSectionForExam(r.Context(), a.db, tenantID, examID, *req.SectionID); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	// Stimulus axis is mutex (ADR-0012). A question carries a stimulus
	// through stimulus_id (direct) OR group_id (group-mediated snapshot),
	// never both. The DB has a CHECK constraint as defence in depth; here
	// we surface a structured 422 instead of letting the constraint hit.
	hasStimulus := req.StimulusID != nil && *req.StimulusID != ""
	hasGroup := req.GroupID != nil && *req.GroupID != ""
	if hasStimulus && hasGroup {
		writeValidationError(w, map[string]string{
			"stimulusId": "Cannot set both stimulusId and groupId; pick one",
		}, r)
		return
	}
	if hasStimulus {
		if errs := examsmodule.ValidateStimulusForExam(r.Context(), a.db, tenantID, examID, *req.StimulusID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}
	if hasGroup {
		if errs := examsmodule.ValidateGroupForExam(r.Context(), a.db, tenantID, examID, *req.GroupID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// Kisi-kisi axis (ADR-0012, refined Phase 9.8). When uses_kisi_kisi=true:
	//
	//   - If the request points at an existing slot, validate it.
	//   - Otherwise we auto-create a slot below carrying the inline
	//     pedagogical fields. The blueprint itself is auto-created via
	//     ensureExamBlueprint when missing. This replaces the old
	//     "must load template before authoring" gate.
	//
	// When uses_kisi_kisi=false the link is optional and we leave the
	// behaviour untouched.
	usesKisiKisi, err := examsmodule.LoadExamUsesKisiKisi(r.Context(), a.db, tenantID, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "exam_lookup_failed", "Could not load exam state", r)
		return
	}
	if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
		if errs := examsmodule.ValidateSlotForExam(r.Context(), a.db, tenantID, examID, *req.BlueprintSlotID, req.ForceLink, ""); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	points := 1.0
	if req.Points != nil {
		points = *req.Points
	}
	scoringMode := req.ScoringMode
	if scoringMode == "" {
		scoringMode = "correct_all"
	}
	sortOrder := 0
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	} else {
		sortOrder = examsmodule.ResolveQuestionPosition(
			r.Context(), a.db,
			examID,
			ptrToString(req.SectionID),
			ptrToString(req.GroupID),
		)
	}
	contentHash := questionsdomain.HashContent(req.Content)

	// Block duplicate question content within the same exam (committed rows).
	if examsmodule.QuestionContentExists(r.Context(), a.db, examID, contentHash) {
		writeValidationError(w, map[string]string{
			"content": "A question with the same text already exists in this exam",
		}, r)
		return
	}

	result, err := examsmodule.ExecuteCreateQuestionTransaction(r.Context(), a.db, func(tx *sql.Tx) (examsmodule.CreateQuestionTxResult, error) {
		// Auto-blueprint + auto-slot path (Phase 9.8). When the exam tracks
		// kisi-kisi but the request does not point at an existing slot, we
		// ensure a blueprint exists and append a new slot carrying the
		// inline metadata fields. The newly-minted slot id is then used as
		// the question's binding.
		slotIDForInsert := ""
		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
			slotIDForInsert = *req.BlueprintSlotID
		} else if usesKisiKisi {
			blueprintID, berr := blueprintsmodule.EnsureExamBlueprint(r.Context(), tx, tenantID, examID)
			if berr != nil {
				return examsmodule.CreateQuestionTxResult{}, berr
			}
			newSlotID, serr := blueprintsmodule.AppendExamBlueprintSlot(r.Context(), tx, blueprintID, toDomainSlotPayload(slotPayload{
				CPElementID:         req.CPElementID,
				CapaianPembelajaran: req.CapaianPembelajaran,
				ElemenCP:            req.ElemenCP,
				TujuanPembelajaran:  req.TujuanPembelajaran,
				MateriPokok:         req.MateriPokok,
				Kelas:               req.Kelas,
				Semester:            req.Semester,
				IndikatorSoal:       req.IndikatorSoal,
				CognitiveLevel:      req.CognitiveLevel,
				Difficulty:          req.Difficulty,
				QuestionType:        &req.QuestionType,
				Points:              &points,
			}))
			if serr != nil {
				return examsmodule.CreateQuestionTxResult{}, serr
			}
			slotIDForInsert = newSlotID
		}

		id, err := examsmodule.InsertQuestion(r.Context(), tx, examsmodule.CreateQuestionRow{
			TenantID: tenantID, ExamID: examID, SectionID: ptrToString(req.SectionID), QuestionType: req.QuestionType,
			Content: req.Content, Explanation: req.Explanation, CorrectAnswer: req.CorrectAnswer, Rubric: string(req.Rubric),
			Points: points, SortOrder: sortOrder, ScoringMode: scoringMode, WrongPenaltyPct: req.WrongPenaltyPct,
			ShuffleOpts: req.ShuffleOpts, ContentHash: contentHash, ContentNorm: questionsdomain.NormalizeQuestionContent(req.Content),
			CreatedBy: auth.UserID, BlueprintSlotID: slotIDForInsert, StimulusID: ptrToString(req.StimulusID), GroupID: ptrToString(req.GroupID),
		})
		if err != nil {
			return examsmodule.CreateQuestionTxResult{}, err
		}

		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" && req.ForceLink {
			if err := examsmodule.ClearOtherQuestionSlotLinks(r.Context(), tx, *req.BlueprintSlotID, id); err != nil {
				return examsmodule.CreateQuestionTxResult{}, err
			}
		}

		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" {
			inlinePatch := slotPayload{CPElementID: req.CPElementID, CapaianPembelajaran: req.CapaianPembelajaran, ElemenCP: req.ElemenCP, TujuanPembelajaran: req.TujuanPembelajaran, MateriPokok: req.MateriPokok, Kelas: req.Kelas, Semester: req.Semester, IndikatorSoal: req.IndikatorSoal, CognitiveLevel: req.CognitiveLevel, Difficulty: req.Difficulty}
			if blueprintsdomain.HasSlotPayloadMetadata(toDomainSlotPayload(inlinePatch)) {
				if _, err := blueprintsmodule.UpdateExamBlueprintSlot(r.Context(), tx, *req.BlueprintSlotID, toDomainSlotPayload(inlinePatch)); err != nil {
					return examsmodule.CreateQuestionTxResult{}, err
				}
			}
		}

		if err := examsmodule.InsertQuestionOptions(r.Context(), tx, tenantID, id, examsmodule.OptionReplacementsFromQuestionOptions(req.Options)); err != nil {
			return examsmodule.CreateQuestionTxResult{}, err
		}
		return examsmodule.CreateQuestionTxResult{QuestionID: id, SlotID: slotIDForInsert}, nil
	})
	if err != nil {
		a.logger.Error("create question failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not create question", r)
		return
	}
	id := result.QuestionID
	slotIDForInsert := result.SlotID

	a.audit(r.Context(), &tenantID, auth.UserID, "questions.create", "exam_question", id, r)
	resp := map[string]any{"id": id}
	if slotIDForInsert != "" {
		resp["slotId"] = slotIDForInsert
		a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.slot_filled", "exam_blueprint_slot", slotIDForInsert, r)
	}
	writeJSON(w, http.StatusCreated, resp)
}

// --- Update question ---

// handleCreateQuestionFromSlot is the slot-first authoring entry point
// (ADR-0011). It mirrors handleCreateQuestion but the slot's
// pedagogical metadata (questionType, points) is the source of truth
// when not overridden in the body, and the link is established in the
// same transaction.
//
// Body: { slotId, content, explanation?, correctAnswer?, rubric?,
//
//	points?, scoringMode?, wrongPenaltyPct?, options?,
//	questionType? (override; defaults to slot's), forceLink? }

// From exams_access_helpers.go

func toExamsAuth(auth *AuthContext) examsmodule.AuthContext {
	if auth == nil {
		return examsmodule.AuthContext{}
	}
	return examsmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}
}

func hashContentValue(content *string) string {
	if content == nil {
		return ""
	}
	return questionsdomain.HashContent(*content)
}

func normalizeQuestionContentValue(content *string) string {
	if content == nil {
		return ""
	}
	return questionsdomain.NormalizeQuestionContent(*content)
}

func (a *App) handleUpdateQuestion(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	qid := r.PathValue("questionId")

	auth := AuthFromContext(r.Context())
	examID, ok := examsmodule.NewHandler(a.examModuleDeps()).RequireQuestionWriteAccess(w, r, tenantID, toExamsAuth(auth), qid)
	if !ok {
		return
	}

	var req struct {
		SectionID       *string                       `json:"sectionId"`
		GroupID         *string                       `json:"groupId"`
		StimulusID      *string                       `json:"stimulusId"`
		QuestionType    *string                       `json:"questionType"`
		Content         *string                       `json:"content"`
		Explanation     *string                       `json:"explanation"`
		CorrectAnswer   *string                       `json:"correctAnswer"`
		Rubric          *json.RawMessage              `json:"rubric"`
		Points          *float64                      `json:"points"`
		SortOrder       *int                          `json:"sortOrder"`
		ScoringMode     *string                       `json:"scoringMode"`
		WrongPenaltyPct *float64                      `json:"wrongPenaltyPct"`
		ShuffleOpts     *bool                         `json:"shuffleOptionsOverride"`
		BlueprintSlotID *string                       `json:"blueprintSlotId"`
		ForceLink       bool                          `json:"forceLink"`
		Options         *[]examsmodule.QuestionOption `json:"options"`
		// Phase 9.8 — inline kisi-kisi metadata writes through to the
		// bound slot. Frontend gates whether these fields are editable
		// (template-locked vs auto-blueprint).
		CompetencyCode        *string `json:"competencyCode"`
		CompetencyDescription *string `json:"competencyDescription"`
		Materi                *string `json:"materi"`
		Indikator             *string `json:"indikator"`
		CognitiveLevel        *string `json:"cognitiveLevel"`
		Difficulty            *string `json:"difficulty"`
		CPElementID           *string `json:"cpElementId"`
		CapaianPembelajaran   *string `json:"capaianPembelajaran"`
		ElemenCP              *string `json:"elemenCp"`
		TujuanPembelajaran    *string `json:"tujuanPembelajaran"`
		MateriPokok           *string `json:"materiPokok"`
		Kelas                 *string `json:"kelas"`
		Semester              *string `json:"semester"`
		IndikatorSoal         *string `json:"indikatorSoal"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(slotPayload{
		CPElementID:         req.CPElementID,
		CapaianPembelajaran: req.CapaianPembelajaran,
		ElemenCP:            req.ElemenCP,
		TujuanPembelajaran:  req.TujuanPembelajaran,
		MateriPokok:         req.MateriPokok,
		Kelas:               req.Kelas,
		Semester:            req.Semester,
		IndikatorSoal:       req.IndikatorSoal,
		CognitiveLevel:      req.CognitiveLevel,
		Difficulty:          req.Difficulty,
		QuestionType:        req.QuestionType,
		Points:              req.Points,
	})); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	// Kisi-kisi axis (ADR-0012). When uses_kisi_kisi=true the caller
	// cannot null out blueprint_slot_id without first toggling kisi-kisi
	// off. New slot bindings must validate against the exam's blueprint.
	usesKisiKisi, err := examsmodule.LoadExamUsesKisiKisi(r.Context(), a.db, tenantID, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "exam_lookup_failed", "Could not load exam state", r)
		return
	}
	if req.BlueprintSlotID != nil {
		if *req.BlueprintSlotID == "" {
			if usesKisiKisi {
				writeValidationError(w, map[string]string{
					"blueprintSlotId": "Cannot clear slot link while exam uses kisi-kisi",
				}, r)
				return
			}
		} else {
			if errs := examsmodule.ValidateSlotForExam(r.Context(), a.db, tenantID, examID, *req.BlueprintSlotID, req.ForceLink, qid); len(errs) > 0 {
				writeValidationError(w, errs, r)
				return
			}
		}
	}

	// Stimulus axis (ADR-0012) — mutex on update too. We compute the
	// post-state using current row values when the patch omits a field.
	stimGroupState, err := examsmodule.LoadQuestionStimulusGroup(r.Context(), a.db, tenantID, qid)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	effStimulus := ""
	if stimGroupState.StimulusID.Valid {
		effStimulus = stimGroupState.StimulusID.String
	}
	if req.StimulusID != nil {
		effStimulus = *req.StimulusID
	}
	effGroup := ""
	if stimGroupState.GroupID.Valid {
		effGroup = stimGroupState.GroupID.String
	}
	if req.GroupID != nil {
		effGroup = *req.GroupID
	}
	if effStimulus != "" && effGroup != "" {
		writeValidationError(w, map[string]string{
			"stimulusId": "Cannot set both stimulusId and groupId; pick one",
		}, r)
		return
	}
	if req.StimulusID != nil && *req.StimulusID != "" {
		if errs := examsmodule.ValidateStimulusForExam(r.Context(), a.db, tenantID, examID, *req.StimulusID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}
	if req.GroupID != nil && *req.GroupID != "" {
		if errs := examsmodule.ValidateGroupForExam(r.Context(), a.db, tenantID, examID, *req.GroupID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// Load current question type + content for post-state validation and
	// duplicate-on-update checks.
	questionState, err := examsmodule.LoadQuestionState(r.Context(), a.db, tenantID, qid)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		return
	}
	curType, curContent, curScoringMode := questionState.Type, questionState.Content, questionState.ScoringMode

	// Validate optional section reassignment belongs to the same exam/tenant
	// (unless cleared). Without this check, a malicious caller can move a
	// question into an unrelated section by guessing UUIDs.
	if req.SectionID != nil && *req.SectionID != "" {
		if errs := examsmodule.ValidateSectionForExam(r.Context(), a.db, tenantID, examID, *req.SectionID); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// If options are provided in the patch, run the type-specific validation
	// against the post-state and check for duplicate content within the exam.
	effectiveContent := curContent
	if req.Content != nil {
		effectiveContent = *req.Content
	}
	effectiveScoringMode := curScoringMode
	if req.ScoringMode != nil {
		effectiveScoringMode = *req.ScoringMode
	}
	effectiveType := curType
	if req.QuestionType != nil && *req.QuestionType != "" {
		// QuestionType is locked when bound to a template slot.
		slotID, _ := examsmodule.LoadQuestionSlotID(r.Context(), a.db, tenantID, qid)
		locked, lockErr := blueprintsmodule.IsTemplateSlotLocked(r.Context(), a.db, tenantID, slotID.String)
		if slotID.Valid && slotID.String != "" && lockErr == nil && locked && *req.QuestionType != curType {
			writeValidationError(w, map[string]string{
				"questionType": "Type is locked from template; unlink the slot first",
			}, r)
			return
		}
		switch *req.QuestionType {
		case "multiple_choice", "true_false", "short_answer", "essay":
			effectiveType = *req.QuestionType
		default:
			writeValidationError(w, map[string]string{
				"questionType": "Unsupported question type",
			}, r)
			return
		}
	}
	if req.Options != nil {
		if errs := examsmodule.ValidateQuestionPayload(effectiveType, effectiveContent, effectiveScoringMode, *req.Options); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	} else if req.Content != nil || req.ScoringMode != nil || req.QuestionType != nil {
		// No new options supplied. Validate against existing options so a
		// content/scoringMode/questionType patch alone cannot break invariants.
		existingOptions := examsmodule.NewHandler(a.examModuleDeps()).LoadOptions(r, qid)
		if errs := examsmodule.ValidateQuestionPayload(effectiveType, effectiveContent, effectiveScoringMode, existingOptions); len(errs) > 0 {
			writeValidationError(w, errs, r)
			return
		}
	}

	// Duplicate-on-update: if content is changing, ensure no other question
	// in this exam has the same content_hash.
	if req.Content != nil {
		newHash := questionsdomain.HashContent(*req.Content)
		if examsmodule.QuestionContentDuplicateExists(r.Context(), a.db, tenantID, examID, newHash, qid) {
			writeValidationError(w, map[string]string{
				"content": "Another question with the same text already exists in this exam",
			}, r)
			return
		}
	}

	// Validate scoringMode enum. The DB has CHECK constraints but surfacing
	// a structured field error is friendlier than a 500.
	if req.ScoringMode != nil {
		switch *req.ScoringMode {
		case "", "correct_all", "correct_one", "percentage":
		default:
			writeValidationError(w, map[string]string{
				"scoringMode": "Invalid scoring mode",
			}, r)
			return
		}
	}
	if req.WrongPenaltyPct != nil {
		if *req.WrongPenaltyPct < 0 || *req.WrongPenaltyPct > 1 {
			writeValidationError(w, map[string]string{
				"wrongPenaltyPct": "Must be between 0 and 1",
			}, r)
			return
		}
	}

	q, args := examsmodule.BuildQuestionUpdateSQL(qid, tenantID, examsmodule.QuestionUpdatePatch{
		SectionID:       req.SectionID,
		GroupID:         req.GroupID,
		StimulusID:      req.StimulusID,
		QuestionType:    req.QuestionType,
		EffectiveType:   effectiveType,
		CurrentType:     curType,
		Content:         req.Content,
		ContentHash:     hashContentValue(req.Content),
		ContentNorm:     normalizeQuestionContentValue(req.Content),
		Explanation:     req.Explanation,
		CorrectAnswer:   req.CorrectAnswer,
		Rubric:          req.Rubric,
		Points:          req.Points,
		SortOrder:       req.SortOrder,
		ScoringMode:     req.ScoringMode,
		WrongPenaltyPct: req.WrongPenaltyPct,
		ShuffleOpts:     req.ShuffleOpts,
		BlueprintSlotID: req.BlueprintSlotID,
	})

	if len(args) == 0 && req.Options == nil && req.SectionID == nil && req.BlueprintSlotID == nil && req.StimulusID == nil && req.GroupID == nil &&
		req.CPElementID == nil && req.CapaianPembelajaran == nil && req.ElemenCP == nil && req.TujuanPembelajaran == nil &&
		req.MateriPokok == nil && req.Kelas == nil && req.Semester == nil && req.IndikatorSoal == nil &&
		req.CognitiveLevel == nil && req.Difficulty == nil {
		writeJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "no_change"})
		return
	}

	txResult, err := examsmodule.ExecuteUpdateQuestionTransaction(r.Context(), a.db, func(tx *sql.Tx) (examsmodule.UpdateQuestionTxResult, error) {
		if req.BlueprintSlotID != nil && *req.BlueprintSlotID != "" && req.ForceLink {
			if err := examsmodule.ClearOtherQuestionSlotLinks(r.Context(), tx, *req.BlueprintSlotID, qid); err != nil {
				return examsmodule.UpdateQuestionTxResult{}, err
			}
		}
		if err := examsmodule.ExecuteQuestionUpdate(r.Context(), tx, q, args...); err != nil {
			return examsmodule.UpdateQuestionTxResult{}, err
		}
		if req.Options != nil {
			if err := examsmodule.ReplaceQuestionOptions(r.Context(), tx, tenantID, qid, examsmodule.OptionReplacementsFromQuestionOptions(*req.Options)); err != nil {
				return examsmodule.UpdateQuestionTxResult{}, err
			}
		}
		slotPatch := slotPayload{CPElementID: req.CPElementID, CapaianPembelajaran: req.CapaianPembelajaran, ElemenCP: req.ElemenCP, TujuanPembelajaran: req.TujuanPembelajaran, MateriPokok: req.MateriPokok, Kelas: req.Kelas, Semester: req.Semester, IndikatorSoal: req.IndikatorSoal, CognitiveLevel: req.CognitiveLevel, Difficulty: req.Difficulty}
		if blueprintsdomain.HasSlotPayloadMetadata(toDomainSlotPayload(slotPatch)) {
			effectiveSlotID := examsmodule.ResolveQuestionSlotID(r.Context(), tx, tenantID, qid, req.BlueprintSlotID)
			if effectiveSlotID != "" {
				updated, err := blueprintsmodule.UpdateExamBlueprintSlot(r.Context(), tx, effectiveSlotID, toDomainSlotPayload(slotPatch))
				if err != nil {
					return examsmodule.UpdateQuestionTxResult{}, err
				}
				return examsmodule.UpdateQuestionTxResult{SlotID: effectiveSlotID, SlotUpdated: updated}, nil
			}
		}
		return examsmodule.UpdateQuestionTxResult{}, nil
	})
	if err != nil {
		a.logger.Error("update question failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed", "Could not update question", r)
		return
	}
	if txResult.SlotUpdated {
		a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.slot_updated", "exam_blueprint_slot", txResult.SlotID, r)
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "questions.update", "exam_question", qid, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": qid, "status": "updated"})
}

// --- Delete question ---

// From blueprint_slots_create_types.go

type agentCreateBlueprintSlotsArgs struct {
	ExamID      string                               `json:"examId"`
	Topic       string                               `json:"topic,omitempty"`
	Slots       []questionsdomain.BlueprintSlotDraft `json:"slots"`
	Warnings    []string                             `json:"warnings,omitempty"`
	CPStatus    string                               `json:"cpStatus,omitempty"`
	CPSource    string                               `json:"cpSource,omitempty"`
	Confirmable bool                                 `json:"confirmable"`
}

// From blueprint_slot_edit_types.go

type agentEditBlueprintSlotArgs struct {
	SlotID      string      `json:"slotId"`
	Instruction string      `json:"instruction,omitempty"`
	Before      slotPayload `json:"before"`
	After       slotPayload `json:"after"`
}

type blueprintSlotAIEditResponse struct {
	ProposalID string                      `json:"proposalId"`
	Workflow   orchestrator.Workflow       `json:"workflow"`
	Before     slotPayload                 `json:"before"`
	After      slotPayload                 `json:"after"`
	Diff       []orchestrator.SlotEditDiff `json:"diff"`
	Warnings   []string                    `json:"warnings,omitempty"`
	Preview    string                      `json:"preview"`
}

// Blueprint slots — the structural definition of an assessment unit.
// Per ADR-0010, slots exist in two parallel tables:
//
//   blueprint_template_slots — owned by a blueprint_template (library)
//   exam_blueprint_slots     — cloned snapshot owned by exam_blueprints
//
// Mutation patterns differ:
//   - Template slots are edited in the library before any clone
//   - Exam slots can be edited only while the exam_blueprint is 'draft'
//     (locked once the parent exam is published)
//
// Both share the same field shape (competency, level, difficulty, type,
// points, AKM dimensions, optional stimulus_id), so we share validation
// and SET-clause assembly. The parent table is supplied at the handler
// boundary.

func (a *App) registerBlueprintSlotRoutes(mux *http.ServeMux) {
	// Template slots
	mux.HandleFunc("GET /api/v1/blueprint-templates/{id}/slots", a.handleListTemplateSlots)
	mux.HandleFunc("POST /api/v1/blueprint-templates/{id}/slots", a.handleCreateTemplateSlot)
	mux.HandleFunc("POST /api/v1/blueprint-templates/{id}/slots/bulk", a.handleBulkAddTemplateSlots)
	mux.HandleFunc("PATCH /api/v1/blueprint-template-slots/{slotId}", a.handleUpdateTemplateSlot)
	mux.HandleFunc("DELETE /api/v1/blueprint-template-slots/{slotId}", a.handleDeleteTemplateSlot)

	// Exam blueprint slots (mutate the cloned snapshot inside an exam)
	mux.HandleFunc("GET /api/v1/exams/{id}/blueprint", a.handleGetExamBlueprint)
	mux.HandleFunc("GET /api/v1/exams/{id}/blueprint/slots", a.handleListExamBlueprintSlots)
	mux.HandleFunc("GET /api/v1/exams/{id}/slots-with-questions", a.handleListSlotsWithQuestions)
	mux.HandleFunc("POST /api/v1/exams/{id}/blueprint/slots", a.handleCreateExamBlueprintSlot)
	mux.HandleFunc("PATCH /api/v1/exam-blueprint-slots/{slotId}", a.handleUpdateExamBlueprintSlot)
	mux.HandleFunc("DELETE /api/v1/exam-blueprint-slots/{slotId}", a.handleDeleteExamBlueprintSlot)
	mux.HandleFunc("PATCH /api/v1/exam-blueprint-slots/{slotId}/assign-question", a.handleAssignQuestionToSlot)
}

func slotPayloadComparableInputFromApp(p slotPayload) orchestrator.SlotPayloadComparableInput {
	return orchestrator.SlotPayloadComparableInputFromPointers(p.CapaianPembelajaran, p.ElemenCP, p.TujuanPembelajaran, p.MateriPokok, p.CognitiveLevel, p.Difficulty, p.IndikatorSoal, p.QuestionType)
}

type slotPayload struct {
	Position              *int     `json:"position,omitempty"`
	CompetencyID          *string  `json:"competencyId,omitempty"`
	CompetencyCode        *string  `json:"competencyCode,omitempty"`
	CompetencyDescription *string  `json:"competencyDescription,omitempty"`
	Materi                *string  `json:"materi,omitempty"`
	Indikator             *string  `json:"indikator,omitempty"`
	CognitiveLevel        *string  `json:"cognitiveLevel,omitempty"`
	Difficulty            *string  `json:"difficulty,omitempty"`
	QuestionType          *string  `json:"questionType,omitempty"`
	Points                *float64 `json:"points,omitempty"`
	StimulusID            *string  `json:"stimulusId,omitempty"`
	CPElementID           *string  `json:"cpElementId,omitempty"`
	CapaianPembelajaran   *string  `json:"capaianPembelajaran,omitempty"`
	ElemenCP              *string  `json:"elemenCp,omitempty"`
	TujuanPembelajaran    *string  `json:"tujuanPembelajaran,omitempty"`
	MateriPokok           *string  `json:"materiPokok,omitempty"`
	Kelas                 *string  `json:"kelas,omitempty"`
	Semester              *string  `json:"semester,omitempty"`
	IndikatorSoal         *string  `json:"indikatorSoal,omitempty"`
}

// validateSlot returns a (fields, ok) tuple for slot payloads.
func validateSlot(p slotPayload, isCreate bool) map[string]string {
	_ = isCreate // reserved for create-only checks
	return blueprintsdomain.ValidateMerdekaSlotPayload(toDomainSlotPayload(p))
}

func toDomainSlotPayload(p slotPayload) blueprintsdomain.SlotPayload {
	return blueprintsdomain.SlotPayload{
		Position: p.Position, CompetencyID: p.CompetencyID, CompetencyCode: p.CompetencyCode,
		CompetencyDescription: p.CompetencyDescription, Materi: p.Materi, Indikator: p.Indikator,
		CognitiveLevel: p.CognitiveLevel, Difficulty: p.Difficulty, QuestionType: p.QuestionType, Points: p.Points,
		StimulusID: p.StimulusID, CPElementID: p.CPElementID, CapaianPembelajaran: p.CapaianPembelajaran,
		ElemenCP: p.ElemenCP, TujuanPembelajaran: p.TujuanPembelajaran, MateriPokok: p.MateriPokok,
		Kelas: p.Kelas, Semester: p.Semester, IndikatorSoal: p.IndikatorSoal,
	}
}

func fromDomainSlotPayload(p blueprintsdomain.SlotPayload) slotPayload {
	return slotPayload{
		Position: p.Position, CompetencyID: p.CompetencyID, CompetencyCode: p.CompetencyCode,
		CompetencyDescription: p.CompetencyDescription, Materi: p.Materi, Indikator: p.Indikator,
		CognitiveLevel: p.CognitiveLevel, Difficulty: p.Difficulty, QuestionType: p.QuestionType, Points: p.Points,
		StimulusID: p.StimulusID, CPElementID: p.CPElementID, CapaianPembelajaran: p.CapaianPembelajaran,
		ElemenCP: p.ElemenCP, TujuanPembelajaran: p.TujuanPembelajaran, MateriPokok: p.MateriPokok,
		Kelas: p.Kelas, Semester: p.Semester, IndikatorSoal: p.IndikatorSoal,
	}
}

// =========================================================================
// Template slot handlers
// =========================================================================

func (a *App) handleListTemplateSlots(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	templateID := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, templateID, ActionRead) {
		return
	}
	out, err := blueprintsmodule.ListTemplateSlots(r.Context(), a.db, templateID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load slots", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (a *App) handleCreateTemplateSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	templateID := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, templateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(p)); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	pos := orchestrator.DefaultInt(p.Position, blueprintsmodule.NextSlotPosition(r.Context(), a.db, "blueprint_template_slots", "template_id", templateID))
	id, err := blueprintsmodule.InsertSlot(r.Context(), a.db, "blueprint_template_slots", "template_id", templateID, pos, toDomainSlotPayload(p))
	if err != nil {
		a.logger.Error("create template slot failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed",
			"Could not create slot", r)
		return
	}

	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", templateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.slot_added", "blueprint_template_slot", id, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "position": pos})
}

func (a *App) handleBulkAddTemplateSlots(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	templateID := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, templateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var req struct {
		Slots []slotPayload `json:"slots"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if len(req.Slots) == 0 {
		writeValidationError(w, map[string]string{"slots": "At least one slot is required"}, r)
		return
	}
	if len(req.Slots) > 200 {
		writeValidationError(w, map[string]string{"slots": "Maximum 200 slots per bulk request"}, r)
		return
	}

	// Validate every payload first so we don't leave a half-inserted set.
	for i, p := range req.Slots {
		if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
			return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
		}, tenantID, toDomainSlotPayload(p)); len(errs) > 0 {
			fields := map[string]string{"slots": "Invalid slot at index " + strconv.Itoa(i) + ": see field errors"}
			for k, v := range errs {
				fields["slots."+strconv.Itoa(i)+"."+k] = v
			}
			writeValidationError(w, fields, r)
			return
		}
	}

	domainSlots := make([]blueprintsdomain.SlotPayload, 0, len(req.Slots))
	for _, p := range req.Slots {
		domainSlots = append(domainSlots, toDomainSlotPayload(p))
	}
	result, err := blueprintsmodule.BulkInsertSlots(r.Context(), a.db, blueprintsmodule.BulkInsertSlotsInput{Table: "blueprint_template_slots", ParentCol: "template_id", ParentID: templateID, Slots: domainSlots})
	if err != nil {
		a.logger.Error("bulk slot insert failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed", "Could not insert slots", r)
		return
	}
	ids := result.IDs

	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", templateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.slots_bulk_added", "blueprint_template", templateID, r)
	writeJSON(w, http.StatusCreated, map[string]any{"ids": ids, "count": len(ids)})
}

func (a *App) handleUpdateTemplateSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")

	// Resolve parent template + tenant for access check
	parent, err := blueprintsmodule.ResolveTemplateSlotParent(r.Context(), a.db, slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	if !a.requireBlueprintAccess(w, r, parent.TemplateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	currentPayload, err := blueprintsmodule.LoadSlotPayload(r.Context(), a.db, "blueprint_template_slots", slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	current := fromDomainSlotPayload(currentPayload)
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, parent.TenantID, blueprintsdomain.MergeSlotPayload(toDomainSlotPayload(current), toDomainSlotPayload(p))); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}

	updated, err := blueprintsmodule.UpdateSlot(r.Context(), a.db, "blueprint_template_slots", slotID, toDomainSlotPayload(p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update slot", r)
		return
	}
	if !updated {
		writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "no_change"})
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", parent.TemplateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &parent.TenantID, auth.UserID,
		"blueprint_templates.slot_updated", "blueprint_template_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "updated"})
}

func (a *App) handleDeleteTemplateSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")

	parent, err := blueprintsmodule.ResolveTemplateSlotParent(r.Context(), a.db, slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	if !a.requireBlueprintAccess(w, r, parent.TemplateID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	if err := blueprintsmodule.DeleteTemplateSlot(r.Context(), a.db, slotID); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed",
			"Could not delete slot", r)
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "blueprint_templates", "blueprint_template_slots",
		"template_id", parent.TemplateID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &parent.TenantID, auth.UserID,
		"blueprint_templates.slot_deleted", "blueprint_template_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "deleted"})
}

// handleListSlotsWithQuestions powers the slot-first canvas (ADR-0012).
// Returns every slot for an exam plus the linked question's content +
// type + points + stimulus/group summaries, ordered by slot position.
// Questions that have no blueprint binding are returned in the
// `unlinked` array so the canvas can render an "Unlinked Questions"
// section at the bottom.
//
// Response also carries the blueprint header (curriculum, blueprint
// type) so the frontend can render AKM-aware labels without a separate
// blueprint fetch.
//
// Response shape:
//
//	{
//	  "blueprintType": "reguler" | null,
//	  "slots": [{ slot fields..., question: {...} | null }],
//	  "unlinked": [{ id, content, questionType, points, sortOrder,
//	                 stimulus?, group? }],
//	  "coverage": { filled, total }
//	}
func (a *App) handleListSlotsWithQuestions(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "exams:read") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	result, err := blueprintsmodule.ListSlotsWithQuestions(r.Context(), a.db, examID, tenantID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load slots with questions", r)
		return
	}
	resp := map[string]any{
		"slots":    result.Slots,
		"unlinked": result.Unlinked,
		"coverage": map[string]int{
			"filled": result.Filled,
			"total":  len(result.Slots),
		},
	}
	if result.SourceTemplateID != nil {
		resp["sourceTemplateId"] = *result.SourceTemplateID
	}
	writeJSON(w, http.StatusOK, resp)
}

// =========================================================================
// Exam blueprint slot handlers
// =========================================================================

func (a *App) handleGetExamBlueprint(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	bp, err := blueprintsmodule.LoadExamBlueprint(r.Context(), a.db, examID, tenantID)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusOK, map[string]any{"blueprint": nil})
		return
	}
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load exam blueprint", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"blueprint": bp})
}

func (a *App) handleListExamBlueprintSlots(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}

	out, err := blueprintsmodule.ListExamBlueprintSlots(r.Context(), a.db, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load slots", r)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
}

func (a *App) handleCreateExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	ref, err := blueprintsmodule.ResolveExamBlueprint(r.Context(), a.db, examID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found",
			"Exam has no blueprint. Create or clone one first.", r)
		return
	}
	if ref.Status == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked (parent exam is published)", r)
		return
	}

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(p)); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	pos := orchestrator.DefaultInt(p.Position, blueprintsmodule.NextSlotPosition(r.Context(), a.db, "exam_blueprint_slots", "exam_blueprint_id", ref.BlueprintID))
	id, err := blueprintsmodule.InsertSlot(r.Context(), a.db, "exam_blueprint_slots", "exam_blueprint_id", ref.BlueprintID, pos, toDomainSlotPayload(p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed",
			"Could not create slot", r)
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "exam_blueprints", "exam_blueprint_slots",
		"exam_blueprint_id", ref.BlueprintID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_added", "exam_blueprint_slot", id, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "position": pos})
}

func (a *App) handleUpdateExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")
	examID, blueprintID, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked (parent exam is published)", r)
		return
	}

	var p slotPayload
	if err := readJSON(r, &p); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	currentPayload, err := blueprintsmodule.LoadSlotPayload(r.Context(), a.db, "exam_blueprint_slots", slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	current := fromDomainSlotPayload(currentPayload)
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, blueprintsdomain.MergeSlotPayload(toDomainSlotPayload(current), toDomainSlotPayload(p))); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	updated, err := blueprintsmodule.UpdateSlot(r.Context(), a.db, "exam_blueprint_slots", slotID, toDomainSlotPayload(p))
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update slot", r)
		return
	}
	if !updated {
		writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "no_change"})
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "exam_blueprints", "exam_blueprint_slots",
		"exam_blueprint_id", blueprintID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_updated", "exam_blueprint_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "updated"})
}

func (a *App) handleDeleteExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")
	examID, blueprintID, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked", r)
		return
	}
	if err := blueprintsmodule.DeleteExamBlueprintSlot(r.Context(), a.db, slotID); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed",
			"Could not delete slot", r)
		return
	}
	_ = blueprintsmodule.RecomputeBlueprintTotals(r.Context(), a.db, "exam_blueprints", "exam_blueprint_slots",
		"exam_blueprint_id", blueprintID)
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_deleted", "exam_blueprint_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": slotID, "status": "deleted"})
}

// handleAssignQuestionToSlot atomically links a question to a slot,
// unlinking any prior question from the same slot. Per ADR-0010 atomic
// slot-question swap.
//
// Body: { "questionId": "uuid" | null }
//   - questionId provided → unlink any existing question on this slot,
//     then link the new question. Both must belong to the same exam.
//   - questionId null → just clear the link.
func (a *App) handleAssignQuestionToSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	slotID := r.PathValue("slotId")
	examID, _, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state",
			"Blueprint is locked", r)
		return
	}

	var req struct {
		QuestionID *string `json:"questionId"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}

	if err := blueprintsmodule.AssignQuestionToSlotTransaction(r.Context(), a.db, examID, slotID, req.QuestionID); err != nil {
		switch {
		case errors.Is(err, blueprintsmodule.ErrQuestionNotFound):
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Question not found", r)
		case errors.Is(err, blueprintsmodule.ErrQuestionDifferentExam):
			writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Question belongs to a different exam", r)
		default:
			writeErrorJSON(w, http.StatusInternalServerError, "assign_failed", "Could not assign question to slot", r)
		}
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"exam_blueprints.slot_assigned", "exam_blueprint_slot", slotID, r)
	writeJSON(w, http.StatusOK, map[string]any{
		"slotId":     slotID,
		"questionId": req.QuestionID,
		"status":     "assigned",
	})
}

// resolveExamSlotParent returns (examID, blueprintID, blueprintStatus,
// tenantID, ok) for an exam_blueprint_slot lookup. Writes the response
// and returns ok=false on error.
func (a *App) resolveExamSlotParent(
	w http.ResponseWriter, r *http.Request, slotID string,
) (examID, blueprintID, blueprintStatus, tenantID string, ok bool) {
	parent, err := blueprintsmodule.ResolveExamSlotParent(r.Context(), a.db, slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return "", "", "", "", false
	}
	return parent.ExamID, parent.BlueprintID, parent.BlueprintStatus, parent.TenantID, true
}

func (a *App) registerBlueprintSlotAIRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/exam-blueprint-slots/{slotId}/ai-edit", a.handleAIEditExamBlueprintSlot)
}

func (a *App) handleAIEditExamBlueprintSlot(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	auth := AuthFromContext(r.Context())
	if auth == nil || auth.UserID == "" {
		writeErrorJSON(w, http.StatusUnauthorized, "unauthorized", "Not authenticated", r)
		return
	}
	slotID := r.PathValue("slotId")
	examID, _, blueprintStatus, tenantID, ok := a.resolveExamSlotParent(w, r, slotID)
	if !ok {
		return
	}
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if blueprintStatus == "locked" {
		writeErrorJSON(w, http.StatusConflict, "invalid_state", "Blueprint is locked", r)
		return
	}
	var req struct {
		Instruction string `json:"instruction"`
	}
	if err := readJSON(r, &req); err != nil || orchestrator.TrimmedValue(req.Instruction) == "" {
		writeValidationError(w, orchestrator.MissingInstructionFields(), r)
		return
	}
	beforePayload, err := blueprintsmodule.LoadSlotPayload(r.Context(), a.db, "exam_blueprint_slots", slotID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Slot not found", r)
		return
	}
	before := fromDomainSlotPayload(beforePayload)
	after, handled := a.buildDeterministicBlueprintSlotRepair(r.Context(), tenantID, examID, req.Instruction, before)
	if !handled {
		after, err = a.generateBlueprintSlotEditDraft(r.Context(), tenantID, auth.UserID, slotID, req.Instruction, before)
	}
	if err != nil {
		a.logger.Error("AI blueprint slot edit failed", "error", err)
		writeErrorJSON(w, http.StatusBadGateway, "ai_error", "AI belum bisa membuat perubahan slot. Coba instruksi yang lebih spesifik.", r)
		return
	}
	merged := fromDomainSlotPayload(blueprintsdomain.MergeSlotPayload(toDomainSlotPayload(before), toDomainSlotPayload(after)))
	merged = a.repairBlueprintSlotEditPayload(r.Context(), tenantID, examID, merged)
	if errs := blueprintsmodule.ValidateTenantKisiKisiPayload(r.Context(), a.db, func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, toDomainSlotPayload(merged)); len(errs) > 0 {
		writeValidationError(w, errs, r)
		return
	}
	diff := orchestrator.BuildSlotEditDiff(slotPayloadComparableInputFromApp(before), slotPayloadComparableInputFromApp(merged))
	if len(diff) == 0 {
		writeValidationError(w, orchestrator.NoMeaningfulSlotChangeFields(), r)
		return
	}
	warnings := blueprintsmodule.BlueprintSlotEditWarnings(r.Context(), a.db, slotID)
	args := agentEditBlueprintSlotArgs{SlotID: slotID, Instruction: req.Instruction, Before: before, After: merged}
	raw := orchestrator.MustJSONBytes(args)
	preview := blueprint.RenderSlotEditPreview(orchestrator.BlueprintDiffsFromSlotEditDiff(diff), warnings)
	proposalID, err := a.createAgentProposal(r, tenantID, auth.UserID, "", orchestrator.WorkflowEditBlueprintSlot, raw, preview)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "proposal_failed", "Could not create proposal", r)
		return
	}
	writeJSON(w, http.StatusOK, blueprintSlotAIEditResponse{ProposalID: proposalID, Workflow: orchestrator.WorkflowEditBlueprintSlot, Before: before, After: merged, Diff: diff, Warnings: warnings, Preview: preview})
}

func (a *App) buildDeterministicBlueprintSlotRepair(ctx context.Context, tenantID, examID, instruction string, before slotPayload) (slotPayload, bool) {
	if !orchestrator.ShouldDeterministicCPRepair(instruction, before.CapaianPembelajaran, before.ElemenCP) {
		return slotPayload{}, false
	}
	ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
	if err != nil {
		return slotPayload{}, false
	}
	after, ok := blueprint.BuildDeterministicCPRepair(instruction, toDomainSlotPayload(before), orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(ctxResp)))
	return fromDomainSlotPayload(after), ok
}

func (a *App) repairBlueprintSlotEditPayload(ctx context.Context, tenantID, examID string, payload slotPayload) slotPayload {
	if !orchestrator.HasTextPtr(payload.ElemenCP) {
		return payload
	}
	ctxResp, err := a.ensureExamCurriculumContext(ctx, tenantID, examID)
	if err != nil {
		return payload
	}
	return fromDomainSlotPayload(blueprint.RepairSlotEditPayload(toDomainSlotPayload(payload), orchestrator.BlueprintCurriculumFromExamCurriculum(orchestrator.ExamCurriculumInputFromModule(ctxResp)).Elements))
}

func (a *App) generateBlueprintSlotEditDraft(ctx context.Context, tenantID, userID, slotID, instruction string, before slotPayload) (slotPayload, error) {
	provider, err := a.resolveAIProvider(ctx, &AuthContext{UserID: userID, EffectiveTenantID: &tenantID}, tenantID)
	if err != nil {
		return slotPayload{}, err
	}
	result, err := blueprint.GenerateSlotEditDraft(ctx, blueprint.GenerateSlotEditDraftInput{SlotID: slotID, Instruction: instruction, Before: toDomainSlotPayload(before)}, func(ctx context.Context, prompt, userMessage string) (string, error) {
		return a.callBlueprintSlotEditLLMJSON(ctx, provider, prompt, userMessage)
	})
	if err != nil {
		if result.ParseError != nil {
			a.logger.Error("blueprint slot edit parse failed", "content", result.Content, "error", result.ParseError, "repairError", result.RepairError)
		}
		return slotPayload{}, err
	}
	return fromDomainSlotPayload(result.Payload), nil
}

func (a *App) callBlueprintSlotEditLLMJSON(ctx context.Context, provider ai.Provider, prompt, userMessage string) (string, error) {
	resp, err := a.callLLMWithProviderOptions(ctx, provider, []ai.Message{{Role: "system", Content: prompt}, {Role: "user", Content: userMessage}}, 0.2, 6000, blueprint.SlotEditResponseFormatOption())
	if err != nil {
		return "", err
	}
	if len(resp.Choices) == 0 {
		return "", blueprint.EmptySlotEditResponseError()
	}
	content := blueprint.ExtractSlotEditJSONContent(resp.Choices[0].Message.Content)
	if content == "" {
		return "", blueprint.EmptySlotEditContentError()
	}
	return content, nil
}

// Blueprint Templates — reusable kisi-kisi structures per ADR-0010.
//
// Templates live in a tenant-wide library and are cloned (snapshot)
// into individual exams via clone_blueprint_to_exam. Templates support
// the full ownership + collaborator model from ADR-0009.
//
// Lifecycle:
//   draft     — under construction
//   published — frozen for use; can still be cloned but not edited
//                without bumping `version` (advisory)
//   archived  — hidden from new selections but retained for audit and
//                so already-cloned exam blueprints keep their lineage

func (a *App) registerBlueprintTemplateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/blueprint-templates", a.handleListBlueprintTemplates)
	mux.HandleFunc("POST /api/v1/blueprint-templates", a.handleCreateBlueprintTemplate)
	mux.HandleFunc("GET /api/v1/blueprint-templates/{id}", a.handleGetBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}", a.handleUpdateBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/publish", a.handlePublishBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/unpublish", a.handleUnpublishBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/archive", a.handleArchiveBlueprintTemplate)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/restore", a.handleRestoreBlueprintTemplate)
	mux.HandleFunc("DELETE /api/v1/blueprint-templates/{id}", a.handleHardDeleteBlueprintTemplate)
}

// handleCloneBlueprintToExam implements:
//
//	POST /api/v1/exams/{id}/blueprint/clone
//	Body: { "templateId": "uuid", "replace": false }
func (a *App) handleCloneBlueprintToExam(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var req struct {
		TemplateID string `json:"templateId"`
		Replace    bool   `json:"replace"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if req.TemplateID == "" {
		writeValidationError(w, map[string]string{"templateId": "templateId is required"}, r)
		return
	}
	if !a.requireBlueprintAccess(w, r, req.TemplateID, ActionRead) {
		return
	}

	auth := AuthFromContext(r.Context())
	result, err := blueprintsmodule.CloneTemplateToExam(r.Context(), a.db, blueprintsmodule.CloneBlueprintInput{TenantID: tenantID, ExamID: examID, TemplateID: req.TemplateID, Replace: req.Replace, UserID: auth.UserID})
	if err != nil {
		switch blueprintsmodule.ClassifyCloneBlueprintError(err) {
		case blueprintsmodule.CloneBlueprintErrorExamNotFound:
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Exam not found", r)
		case blueprintsmodule.CloneBlueprintErrorExamNotDraft:
			writeErrorJSON(w, http.StatusConflict, "invalid_state", "Cannot apply blueprint to a non-draft exam", r)
		case blueprintsmodule.CloneBlueprintErrorBlueprintExists:
			writeErrorJSON(w, http.StatusConflict, "blueprint_exists", "Exam already has a blueprint. Pass replace=true to overwrite.", r)
		case blueprintsmodule.CloneBlueprintErrorTemplateNotFound:
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Template not found", r)
		default:
			a.logger.Error("clone blueprint failed", "error", err)
			writeErrorJSON(w, http.StatusInternalServerError, "clone_failed", "Could not apply blueprint", r)
		}
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "exam_blueprints.cloned", "exam_blueprint", result.BlueprintID, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": result.BlueprintID, "status": "cloned", "examId": examID, "templateId": req.TemplateID, "replaced": result.Replaced})
}

func (a *App) handleExportExamBlueprintToTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	examID := r.PathValue("id")
	if !a.requireExamAccess(w, r, examID, ActionRead) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	var req struct {
		Title        string `json:"title"`
		Description  string `json:"description"`
		SubjectCode  string `json:"subjectCode"`
		GradeOrPhase string `json:"gradeOrPhase"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	if req.Title == "" {
		writeValidationError(w, map[string]string{"title": "title is required"}, r)
		return
	}

	auth := AuthFromContext(r.Context())
	newTemplateID, err := blueprintsmodule.ExportExamBlueprintToTemplate(r.Context(), a.db, blueprintsmodule.ExportExamBlueprintToTemplateInput{TenantID: tenantID, ExamID: examID, OwnerUserID: auth.UserID, Title: req.Title, Description: req.Description, SubjectCode: req.SubjectCode, GradeOrPhase: req.GradeOrPhase})
	if err != nil {
		if blueprintsmodule.IsNoBlueprintExportError(err) {
			writeErrorJSON(w, http.StatusConflict, "no_blueprint", "Exam does not have a blueprint to export. Apply or build one first.", r)
			return
		}
		a.logger.Error("export blueprint template failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "export_failed", "Could not export blueprint template", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID, "blueprint_templates.exported_from_exam", "blueprint_template", newTemplateID, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": newTemplateID, "status": "draft"})
}

func (a *App) handleListBlueprintTemplates(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")
	curriculum := httpx.QueryString(r, "curriculum", "merdeka")
	bptype := httpx.QueryString(r, "type", "")

	filter := blueprintsmodule.TemplateListFilter{Search: search, Status: status, Curriculum: curriculum, Type: bptype, Limit: p.PageSize, Offset: p.Offset}
	total, err := blueprintsmodule.CountBlueprintTemplates(r.Context(), a.db, tenantID, filter)
	if err != nil {
		a.logger.Error("count blueprint templates failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load blueprint templates", r)
		return
	}
	out, err := blueprintsmodule.ListBlueprintTemplates(r.Context(), a.db, tenantID, filter)
	if err != nil {
		a.logger.Error("list blueprint templates failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load blueprint templates", r)
		return
	}
	ids := make([]string, 0, len(out))
	for _, t := range out {
		ids = append(ids, t.ID)
	}

	// Compute canAccess in batch (per ADR-0009 list-response contract)
	auth := AuthFromContext(r.Context())
	access := a.canAccessBlueprintReadBatch(r.Context(), tenantID, auth, ids)
	for i := range out {
		out[i].CanAccess = access[out[i].ID]
	}

	writeJSON(w, http.StatusOK, httpx.NewPaginatedResponse(out, p, total))
}

// canAccessBlueprintReadBatch is the equivalent of the exam/course
// helpers, scoped to blueprint_templates. No subject fallback.
func (a *App) canAccessBlueprintReadBatch(
	ctx context.Context, tenantID string, auth *AuthContext, templateIDs []string,
) map[string]bool {
	out := make(map[string]bool, len(templateIDs))
	if len(templateIDs) == 0 || auth == nil || auth.UserID == "" {
		return out
	}
	if isTenantAdmin(auth) {
		for _, id := range templateIDs {
			out[id] = true
		}
		return out
	}
	access, err := blueprintsmodule.AccessibleTemplateIDs(ctx, a.db, tenantID, auth.UserID, templateIDs)
	if err != nil {
		a.logger.Error("canAccessBlueprintReadBatch query failed", "error", err)
		return out
	}
	return access
}

func (a *App) handleGetBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:read") {
		return
	}
	id := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, id, ActionRead) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	t, err := blueprintsmodule.LoadBlueprintTemplate(r.Context(), a.db, tenantID, id)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Blueprint template not found", r)
		return
	}
	t.CanAccess = true // already verified by requireBlueprintAccess
	writeJSON(w, http.StatusOK, t)
}

func (a *App) handleCreateBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var req struct {
		Title          string `json:"title"`
		Description    string `json:"description"`
		CurriculumCode string `json:"curriculumCode"` // Merdeka-only in current product flow.
		SubjectCode    string `json:"subjectCode"`
		GradeOrPhase   string `json:"gradeOrPhase"`
		BlueprintType  string `json:"blueprintType"` // kept as reguler for Merdeka kisi-kisi
		StrictCoverage *bool  `json:"strictCoverage"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.Title = strings.TrimSpace(req.Title)
	req.CurriculumCode = "merdeka"
	req.BlueprintType = "reguler"

	fields := map[string]string{}
	if req.Title == "" {
		fields["title"] = "Title is required"
	}
	for key, message := range tenancymodule.ValidateTenantPhaseValue(r.Context(), func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
		return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
	}, tenantID, "gradeOrPhase", req.GradeOrPhase) {
		fields[key] = message
	}
	// Blueprints are now finalized around Kurikulum Merdeka only.
	// Older K13/AKM rows remain readable in the database for compatibility,
	// but new templates always use merdeka + reguler.
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}

	strict := false
	if req.StrictCoverage != nil {
		strict = *req.StrictCoverage
	}

	auth := AuthFromContext(r.Context())
	id, err := blueprintsmodule.CreateBlueprintTemplate(r.Context(), a.db, blueprintsmodule.CreateTemplateInput{TenantID: tenantID, OwnerUserID: auth.UserID, Title: req.Title, Description: req.Description, CurriculumCode: req.CurriculumCode, SubjectCode: req.SubjectCode, GradeOrPhase: req.GradeOrPhase, BlueprintType: req.BlueprintType, StrictCoverage: strict})
	if err != nil {
		a.logger.Error("create blueprint template failed", "error", err)
		writeErrorJSON(w, http.StatusInternalServerError, "create_failed",
			"Could not create blueprint template", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.create", "blueprint_template", id, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "status": "draft"})
}

func (a *App) handleUpdateBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	id := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, id, ActionWrite) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	var req struct {
		Title          *string `json:"title"`
		Description    *string `json:"description"`
		SubjectCode    *string `json:"subjectCode"`
		GradeOrPhase   *string `json:"gradeOrPhase"`
		StrictCoverage *bool   `json:"strictCoverage"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if req.GradeOrPhase != nil {
		if fields := tenancymodule.ValidateTenantPhaseValue(r.Context(), func(ctx context.Context, tenantID string) (tenancymodule.EducationProfile, error) {
			return tenancymodule.LoadTenantEducationProfile(ctx, a.db, tenantID)
		}, tenantID, "gradeOrPhase", *req.GradeOrPhase); len(fields) > 0 {
			writeValidationError(w, fields, r)
			return
		}
	}
	updated, err := blueprintsmodule.UpdateBlueprintTemplate(r.Context(), a.db, blueprintsmodule.UpdateTemplateInput{TemplateID: id, TenantID: tenantID, Title: req.Title, Description: req.Description, SubjectCode: req.SubjectCode, GradeOrPhase: req.GradeOrPhase, StrictCoverage: req.StrictCoverage})
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update blueprint template", r)
		return
	}
	if !updated {
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "no_change"})
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.update", "blueprint_template", id, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "updated"})
}

func (a *App) handlePublishBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "published",
		"draft", "Template is not in draft status", "publish")
}

// handleUnpublishBlueprintTemplate returns a published template back
// to draft so its slots / metadata can be edited again. Per user
// feedback (Phase 9.10): once published, downstream changes are
// disallowed by the standards UI; teachers still need to fix typos
// or refine indikator. Reverting to draft is allowed only when the
// template is currently published — archived templates must be
// restored first. Existing exam_blueprints already cloned from this
// template are unaffected (they are independent snapshots).
func (a *App) handleUnpublishBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "draft",
		"published", "Template is not in published status", "unpublish")
}

func (a *App) handleArchiveBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "archived",
		"", "", "archive")
}

func (a *App) handleRestoreBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	a.transitionBlueprintTemplate(w, r, "draft",
		"archived", "Template is not archived", "restore")
}

func (a *App) handleHardDeleteBlueprintTemplate(w http.ResponseWriter, r *http.Request) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	id := r.PathValue("id")
	if !a.requireBlueprintAccess(w, r, id, ActionDelete) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	deleted, err := blueprintsmodule.DeleteBlueprintTemplate(r.Context(), a.db, tenantID, id)
	if err != nil {
		a.logger.Error("hard delete blueprint template failed", "error", err, "templateId", id)
		writeErrorJSON(w, http.StatusInternalServerError, "delete_failed", "Could not permanently delete blueprint", r)
		return
	}
	if !deleted {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Template not found", r)
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates.hard_delete", "blueprint_template", id, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "deleted"})
}

// transitionBlueprintTemplate is a small DRY helper for status-change
// endpoints. When `requiredFrom` is empty, any current status is accepted.
func (a *App) transitionBlueprintTemplate(
	w http.ResponseWriter, r *http.Request,
	to, requiredFrom, conflictMsg, action string,
) {
	if !a.RequirePermission(w, r, "blueprints:write") {
		return
	}
	id := r.PathValue("id")
	// archive/publish are delete-class; restore is write-class. Use
	// ActionDelete for archive/publish so only owner+admin can do it,
	// matching the exam pattern.
	wantedAction := ActionDelete
	if action == "restore" {
		wantedAction = ActionWrite
	}
	if !a.requireBlueprintAccess(w, r, id, wantedAction) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)

	updated, err := blueprintsmodule.TransitionBlueprintTemplate(r.Context(), a.db, tenantID, id, to, requiredFrom)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, action+"_failed",
			"Could not "+action+" template", r)
		return
	}
	if !updated {
		if conflictMsg != "" {
			writeErrorJSON(w, http.StatusConflict, "invalid_state", conflictMsg, r)
		} else {
			writeErrorJSON(w, http.StatusNotFound, "not_found", "Template not found", r)
		}
		return
	}
	auth := AuthFromContext(r.Context())
	a.audit(r.Context(), &tenantID, auth.UserID,
		"blueprint_templates."+action, "blueprint_template", id, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": to})
}
