package app

import (
	"context"
	"io"
	"net/http"

	tenancymodule "morfoschools/backend/internal/modules/tenancy"
)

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
		TenantLogoObjectKey:    tenantLogoObjectKey,
		AllowedLogoContentType: allowedLogoContentType,
	}).RegisterTenantRoutes(mux)
}
