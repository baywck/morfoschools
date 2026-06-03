package app

import (
	"net/http"

	identitymodule "morfoschools/backend/internal/modules/identity"
)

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
