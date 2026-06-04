package identity

import "testing"

func TestHasPermission(t *testing.T) {
	if !HasPermission([]string{"exams:read", "exams:write"}, "exams:write") {
		t.Fatal("expected permission to be found")
	}
	if HasPermission([]string{"exams:read"}, "exams:write") {
		t.Fatal("expected missing permission to be false")
	}
}

func TestHasAnyRole(t *testing.T) {
	roles := []string{"teacher", "academic_admin"}
	if !HasAnyRole(roles, "school_admin", "academic_admin") {
		t.Fatal("expected allowed role to be found")
	}
	if HasAnyRole(roles, "master_admin", "platform_admin") {
		t.Fatal("expected disallowed roles to be false")
	}
	if HasAnyRole(nil, "master_admin") {
		t.Fatal("expected nil roles to be false")
	}
	if HasAnyRole(roles) {
		t.Fatal("expected empty allow-list to be false")
	}
}
