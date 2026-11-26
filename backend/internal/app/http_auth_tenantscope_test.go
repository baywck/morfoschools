package app

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func scopeReq(auth *AuthContext) *http.Request {
	r, _ := http.NewRequest(http.MethodPatch, "/api/v1/tenants/tenant-b/ai-settings", nil)
	return r.WithContext(context.WithValue(r.Context(), ctxKeyAuth, auth))
}

func strptr(s string) *string { return &s }

// tenants:write is held by the TENANT-SCOPED master_admin role, where it
// means "administer my own school". Without a scope check the /tenants/{id}/*
// endpoints would let such an admin read or overwrite another tenant's
// settings just by editing the path.
func TestRequireTenantScopeBlocksCrossTenantAccess(t *testing.T) {
	a := &App{logger: slog.Default()}
	rec := httptest.NewRecorder()

	ok := a.RequireTenantScope(rec, scopeReq(&AuthContext{
		UserID:            "u1",
		IsPlatformAdmin:   false,
		EffectiveTenantID: strptr("tenant-a"),
		Roles:             []string{"master_admin"}, // tenant-scoped copy
	}), "tenant-b")

	if ok {
		t.Fatal("tenant-scoped admin must not reach another tenant")
	}
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (must not confirm the tenant exists)", rec.Code)
	}
}

// The tenant-scoped role carries the SAME slug as the platform one, so a
// role-slug check would wave through exactly the caller above. Only the
// is_platform_admin column may grant the cross-tenant bypass.
func TestRequireTenantScopeIgnoresMasterAdminSlug(t *testing.T) {
	a := &App{logger: slog.Default()}
	for _, roles := range [][]string{
		{"master_admin"},
		{"platform_admin"},
		{"master_admin", "platform_admin", "school_admin"},
	} {
		rec := httptest.NewRecorder()
		if a.RequireTenantScope(rec, scopeReq(&AuthContext{
			UserID:            "u1",
			IsPlatformAdmin:   false,
			EffectiveTenantID: strptr("tenant-a"),
			Roles:             roles,
		}), "tenant-b") {
			t.Fatalf("roles %v: slug alone must not grant cross-tenant access", roles)
		}
	}
}

func TestRequireTenantScopeAllowsOwnTenantAndPlatformAdmin(t *testing.T) {
	a := &App{logger: slog.Default()}

	// Own tenant: allowed.
	rec := httptest.NewRecorder()
	if !a.RequireTenantScope(rec, scopeReq(&AuthContext{
		UserID: "u1", EffectiveTenantID: strptr("tenant-b"),
	}), "tenant-b") {
		t.Fatal("admin must be able to administer their own tenant")
	}

	// Real platform admin: allowed anywhere.
	rec = httptest.NewRecorder()
	if !a.RequireTenantScope(rec, scopeReq(&AuthContext{
		UserID: "u2", IsPlatformAdmin: true, EffectiveTenantID: strptr("tenant-a"),
	}), "tenant-b") {
		t.Fatal("platform admin must cross tenants")
	}

	// No session at all: 401.
	rec = httptest.NewRecorder()
	r, _ := http.NewRequest(http.MethodPatch, "/api/v1/tenants/tenant-b/ai-settings", nil)
	if a.RequireTenantScope(rec, r, "tenant-b") {
		t.Fatal("unauthenticated request must be rejected")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", rec.Code)
	}
}
