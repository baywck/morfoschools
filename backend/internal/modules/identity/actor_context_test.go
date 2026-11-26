package identity

import "testing"

func TestLoadAuthenticatedActorContextWithoutTenantUsesAuthFactsOnly(t *testing.T) {
	actor, err := LoadAuthenticatedActorContext(nil, nil, ActorContextInput{
		UserID:          "user-1",
		Email:           "guru@example.test",
		DisplayName:     "Guru Demo",
		IsPlatformAdmin: true,
		Roles:           []string{"teacher"},
	})
	if err != nil {
		t.Fatalf("LoadAuthenticatedActorContext returned error: %v", err)
	}
	if actor.UserID != "user-1" || actor.DisplayName != "Guru Demo" || actor.Email != "guru@example.test" {
		t.Fatalf("actor auth facts not preserved: %#v", actor)
	}
	if !actor.IsPlatformAdmin {
		t.Fatalf("expected platform admin flag to be preserved")
	}
	if len(actor.Roles) != 1 || actor.Roles[0] != "teacher" {
		t.Fatalf("roles not preserved: %#v", actor.Roles)
	}
	if actor.EffectiveTenantID != nil || actor.Tenant != nil || actor.Teacher != nil {
		t.Fatalf("tenant-backed context should not load without tenant id: %#v", actor)
	}
}

func TestLoadAuthenticatedActorContextCopiesRoles(t *testing.T) {
	roles := []string{"teacher"}
	actor, err := LoadAuthenticatedActorContext(nil, nil, ActorContextInput{Roles: roles})
	if err != nil {
		t.Fatalf("LoadAuthenticatedActorContext returned error: %v", err)
	}
	roles[0] = "school_admin"
	if len(actor.Roles) != 1 || actor.Roles[0] != "teacher" {
		t.Fatalf("actor roles should be copied, got %#v", actor.Roles)
	}
}
