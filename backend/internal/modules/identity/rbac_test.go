package identity

import "testing"

func TestHasPermission(t *testing.T) {
	if HasPermission(nil, "exams:write") {
		t.Errorf("nil permissions should never grant access")
	}
	perms := []string{"exams:read", "exams:write"}
	if !HasPermission(perms, "exams:write") {
		t.Errorf("expected exams:write granted")
	}
	if HasPermission(perms, "users:write") {
		t.Errorf("expected users:write denied")
	}
}
