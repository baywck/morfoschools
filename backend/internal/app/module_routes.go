package app

import (
	"context"
	"io"
	"net/http"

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
