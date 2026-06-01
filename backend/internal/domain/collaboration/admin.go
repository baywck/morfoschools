package collaboration

func IsAdminOverrideRole(isPlatformAdmin bool, roles []string) bool {
	if isPlatformAdmin {
		return true
	}
	for _, r := range roles {
		if r == "master_admin" || r == "platform_admin" {
			return true
		}
	}
	return false
}
