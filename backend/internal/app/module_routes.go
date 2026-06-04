package app

import (
	"context"
	"database/sql"
	"io"
	collabdomain "morfoschools/backend/internal/domain/collaboration"
	questionsdomain "morfoschools/backend/internal/domain/questions"
	curriculummodule "morfoschools/backend/internal/modules/curriculum"
	examsmodule "morfoschools/backend/internal/modules/exams"
	"morfoschools/backend/internal/platform/httpx"
	"net/http"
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
