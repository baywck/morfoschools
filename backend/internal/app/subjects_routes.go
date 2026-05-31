package app

import (
	"net/http"

	subjectsmodule "morfoschools/backend/internal/modules/subjects"
)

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
