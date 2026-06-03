package app

import (
	"context"
	"fmt"
	"net/http"

	collabdomain "morfoschools/backend/internal/domain/collaboration"
	collabmodule "morfoschools/backend/internal/modules/collaboration"
)

// Collaboration helpers per ADR-0009.
//
// Three resources have an explicit ownership + collaborator model:
//   - exams                  via exam_collaborators
//   - courses                via course_collaborators
//   - blueprint_templates    via blueprint_template_collaborators
//
// For exams ONLY, subject-based RBAC is preserved as an institutional
// read-only fallback. A teacher whose teacher_subjects includes the
// exam's subject_id can read the exam (full detail) but cannot write.
// This honors the implicit authority that waka kurikulum / ketua MGMP
// hold in Indonesian schools without forcing per-exam invitations.
//
// Take-exam endpoints (Phase 10: /api/v1/programs/.../exams/.../take)
// MUST NOT call these helpers — student access is enrollment-based
// and these helpers would 404 students on their own assigned exams.

// AccessAction is one of: "read", "write", "manage", "delete".
//
//	read    — list + detail
//	write   — edit metadata, content, blueprint
//	manage  — invite/remove collaborators, transfer ownership
//	delete  — archive, restore, hard-delete
type AccessAction = collabdomain.AccessAction

const (
	ActionRead   = collabdomain.ActionRead
	ActionWrite  = collabdomain.ActionWrite
	ActionManage = collabdomain.ActionManage
	ActionDelete = collabdomain.ActionDelete
)

// CollabRole is the granted role on a resource.
type CollabRole = collabdomain.Role

const (
	RoleOwner           = collabdomain.RoleOwner
	RoleEditor          = collabdomain.RoleEditor
	RoleViewer          = collabdomain.RoleViewer
	RoleSubjectFallback = collabdomain.RoleSubjectFallback
	RoleAdmin           = collabdomain.RoleAdmin
	RoleNone            = collabdomain.RoleNone
)

// isTenantAdmin returns true when the auth context belongs to one of
// the tenant-wide admin roles. These actors override the collaborator
// model on every resource within their tenant. master_admin works
// across tenants; school_admin and academic_admin within their tenant.
func isTenantAdmin(auth *AuthContext) bool {
	if auth == nil {
		return false
	}
	return collabdomain.IsTenantAdmin(auth.Roles)
}

// ResourceAccess describes the highest-priority role the caller has on
// a given resource, plus a boolean per action it implies. Returned by
// the resolver functions and consumed by the require* helpers.
type ResourceAccess = collabdomain.ResourceAccess

// roleAccess maps a role to its action set. Centralized here so the
// access matrix stays in one place.
func roleAccess(role CollabRole) ResourceAccess {
	return collabdomain.RoleAccess(role)
}

// resolveExamAccess computes the highest-priority role the caller has
// on the given exam. Order: tenant admin > owner > editor > viewer >
// subject institutional fallback > none.
//
// Returns RoleNone if the resource is in a different tenant or does
// not exist; the caller maps that to 404.
func (a *App) resolveExamAccess(
	ctx context.Context, tenantID string, auth *AuthContext, examID string,
) (ResourceAccess, error) {
	if tenantID == "" || examID == "" || auth == nil || auth.UserID == "" {
		return ResourceAccess{}, nil
	}

	return collabmodule.ResolveExamAccess(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, examID)
}

// resolveCourseAccess: same shape as exam, no subject fallback.
func (a *App) resolveCourseAccess(
	ctx context.Context, tenantID string, auth *AuthContext, courseID string,
) (ResourceAccess, error) {
	if tenantID == "" || courseID == "" || auth == nil || auth.UserID == "" {
		return ResourceAccess{}, nil
	}
	return collabmodule.ResolveCourseAccess(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, courseID)
}

// resolveBlueprintAccess: blueprint_templates only. exam_blueprints
// inherit access from their parent exam — see resolveExamAccess.
func (a *App) resolveBlueprintAccess(
	ctx context.Context, tenantID string, auth *AuthContext, templateID string,
) (ResourceAccess, error) {
	if tenantID == "" || templateID == "" || auth == nil || auth.UserID == "" {
		return ResourceAccess{}, nil
	}
	return collabmodule.ResolveBlueprintTemplateAccess(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, templateID)
}

// requireExamAccess gates a handler on the requested action against the
// caller's role on the exam. Writes a 404 (read failure) or 403 (write
// failure when reader-level access exists) on rejection — see ADR-0009
// for why the split.
//
// Returns true when the action is allowed.
func (a *App) requireExamAccess(
	w http.ResponseWriter, r *http.Request, examID string, action AccessAction,
) bool {
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return false
	}
	auth := AuthFromContext(r.Context())
	access, err := a.resolveExamAccess(r.Context(), tenantID, auth, examID)
	if err != nil {
		a.logger.Error("resolve exam access failed", "error", err, "examId", examID)
		writeErrorJSON(w, http.StatusInternalServerError, "access_check_failed",
			"Could not verify exam access", r)
		return false
	}
	return enforceAccess(w, r, access, action, "exam")
}

func (a *App) requireCourseAccess(
	w http.ResponseWriter, r *http.Request, courseID string, action AccessAction,
) bool {
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return false
	}
	auth := AuthFromContext(r.Context())
	access, err := a.resolveCourseAccess(r.Context(), tenantID, auth, courseID)
	if err != nil {
		a.logger.Error("resolve course access failed", "error", err, "courseId", courseID)
		writeErrorJSON(w, http.StatusInternalServerError, "access_check_failed",
			"Could not verify course access", r)
		return false
	}
	return enforceAccess(w, r, access, action, "course")
}

func (a *App) requireBlueprintAccess(
	w http.ResponseWriter, r *http.Request, templateID string, action AccessAction,
) bool {
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return false
	}
	auth := AuthFromContext(r.Context())
	access, err := a.resolveBlueprintAccess(r.Context(), tenantID, auth, templateID)
	if err != nil {
		a.logger.Error("resolve blueprint access failed", "error", err, "templateId", templateID)
		writeErrorJSON(w, http.StatusInternalServerError, "access_check_failed",
			"Could not verify blueprint access", r)
		return false
	}
	return enforceAccess(w, r, access, action, "blueprint")
}

// enforceAccess implements the 404-vs-403 split:
//
//   - No role at all → 404 (resource may exist in another tenant; do not leak).
//   - Has read but lacks the requested action → 403 (caller knows it
//     exists, surface the access shortfall so the AI bot can self-correct).
//   - Has the action → return true silently.
func enforceAccess(
	w http.ResponseWriter, r *http.Request,
	access ResourceAccess, action AccessAction, resourceLabel string,
) bool {
	if access.Allows(action) {
		return true
	}
	if access.CanRead {
		writeErrorJSON(w, http.StatusForbidden, "forbidden",
			fmt.Sprintf("You don't have %s access to this %s", action, resourceLabel), r)
		return false
	}
	writeErrorJSON(w, http.StatusNotFound, "not_found",
		fmt.Sprintf("%s not found", resourceLabel), r)
	return false
}

// canAccessExamReadBatch returns a map[examID]bool indicating which
// exams in `examIDs` the caller can read. Used by list endpoints to
// populate the `canAccess` field per ADR-0009 without doing N+1 round
// trips. Tenant admins always get all true.
func (a *App) canAccessExamReadBatch(
	ctx context.Context, tenantID string, auth *AuthContext, examIDs []string,
) map[string]bool {
	access := a.examAccessBatch(ctx, tenantID, auth, examIDs)
	out := make(map[string]bool, len(access))
	for id, acc := range access {
		out[id] = acc.CanRead
	}
	return out
}

func (a *App) examAccessBatch(
	ctx context.Context, tenantID string, auth *AuthContext, examIDs []string,
) map[string]ResourceAccess {
	out := make(map[string]ResourceAccess, len(examIDs))
	if len(examIDs) == 0 || auth == nil || auth.UserID == "" {
		return out
	}
	if isTenantAdmin(auth) {
		admin := roleAccess(RoleAdmin)
		for _, id := range examIDs {
			out[id] = admin
		}
		return out
	}
	access, err := collabmodule.ExamAccessBatch(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, examIDs)
	if err != nil {
		a.logger.Error("examAccessBatch query failed", "error", err)
		return out
	}
	return access
}
