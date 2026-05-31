package app

import (
	"net/http"

	programmodule "morfoschools/backend/internal/modules/programs"
)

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
