package app

import identitymodule "morfoschools/backend/internal/modules/identity"

func archivedEmailFor(userID string) string {
	return identitymodule.ArchivedEmailFor(userID)
}

func isArchivedEmail(email string) bool {
	return identitymodule.IsArchivedEmail(email)
}
