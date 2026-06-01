package collaboration

type AccessAction string

const (
	ActionRead   AccessAction = "read"
	ActionWrite  AccessAction = "write"
	ActionManage AccessAction = "manage"
	ActionDelete AccessAction = "delete"
)

type Role string

const (
	RoleOwner           Role = "owner"
	RoleEditor          Role = "editor"
	RoleViewer          Role = "viewer"
	RoleSubjectFallback Role = "subject_fallback"
	RoleAdmin           Role = "admin"
	RoleNone            Role = ""
)

type ResourceAccess struct {
	Role      Role
	CanRead   bool
	CanWrite  bool
	CanManage bool
	CanDelete bool
}

func (a ResourceAccess) Allows(action AccessAction) bool {
	switch action {
	case ActionRead:
		return a.CanRead
	case ActionWrite:
		return a.CanWrite
	case ActionManage:
		return a.CanManage
	case ActionDelete:
		return a.CanDelete
	}
	return false
}

func RoleAccess(role Role) ResourceAccess {
	switch role {
	case RoleAdmin:
		return ResourceAccess{Role: role, CanRead: true, CanWrite: true, CanManage: true, CanDelete: true}
	case RoleOwner:
		return ResourceAccess{Role: role, CanRead: true, CanWrite: true, CanManage: true, CanDelete: true}
	case RoleEditor:
		return ResourceAccess{Role: role, CanRead: true, CanWrite: true}
	case RoleViewer:
		return ResourceAccess{Role: role, CanRead: true}
	case RoleSubjectFallback:
		return ResourceAccess{Role: role, CanRead: true}
	default:
		return ResourceAccess{Role: RoleNone}
	}
}

func IsTenantAdmin(roles []string) bool {
	for _, r := range roles {
		switch r {
		case "master_admin", "school_admin", "academic_admin":
			return true
		}
	}
	return false
}
