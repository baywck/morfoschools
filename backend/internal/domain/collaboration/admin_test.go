package collaboration

import "testing"

func TestResourceAccessAllows(t *testing.T) {
	admin := RoleAccess(RoleAdmin)
	for _, action := range []AccessAction{ActionRead, ActionWrite, ActionManage, ActionDelete} {
		if !admin.Allows(action) {
			t.Fatalf("expected admin to allow %s", action)
		}
	}

	viewer := RoleAccess(RoleViewer)
	if !viewer.Allows(ActionRead) {
		t.Fatal("expected viewer to allow read")
	}
	if viewer.Allows(ActionWrite) || viewer.Allows(ActionManage) || viewer.Allows(ActionDelete) {
		t.Fatal("expected viewer to deny write/manage/delete")
	}

	if RoleAccess(RoleNone).Allows(ActionRead) {
		t.Fatal("expected none role to deny read")
	}
}

func TestIsTenantAdmin(t *testing.T) {
	if !IsTenantAdmin([]string{"teacher", "academic_admin"}) {
		t.Fatal("expected academic_admin to be tenant admin")
	}
	if !IsTenantAdmin([]string{"school_admin"}) {
		t.Fatal("expected school_admin to be tenant admin")
	}
	if !IsTenantAdmin([]string{"master_admin"}) {
		t.Fatal("expected master_admin to be tenant admin")
	}
	if IsTenantAdmin([]string{"teacher", "student"}) {
		t.Fatal("expected teacher/student roles not to be tenant admin")
	}
}

func TestIsAdminOverrideRole(t *testing.T) {
	cases := []struct {
		name            string
		isPlatformAdmin bool
		roles           []string
		want            bool
	}{
		{name: "nil roles", want: false},
		{name: "teacher", roles: []string{"teacher"}, want: false},
		{name: "school admin is not override", roles: []string{"school_admin"}, want: false},
		{name: "master admin", roles: []string{"master_admin"}, want: true},
		{name: "platform flag", isPlatformAdmin: true, roles: []string{"teacher"}, want: true},
		{name: "platform role", roles: []string{"platform_admin"}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsAdminOverrideRole(tc.isPlatformAdmin, tc.roles); got != tc.want {
				t.Fatalf("IsAdminOverrideRole() = %v, want %v", got, tc.want)
			}
		})
	}
}
