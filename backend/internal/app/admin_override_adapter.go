package app

import collabdomain "morfoschools/backend/internal/domain/collaboration"

func isAdminOverrideRole(auth *AuthContext) bool {
	if auth == nil {
		return false
	}
	return collabdomain.IsAdminOverrideRole(auth.IsPlatformAdmin, auth.Roles)
}
