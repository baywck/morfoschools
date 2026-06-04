package app

import (
	"context"
	"fmt"
	collabdomain "morfoschools/backend/internal/domain/collaboration"
	"net/http"
	"strings"

	collabmodule "morfoschools/backend/internal/modules/collaboration"
)

// HTTP handlers for collaborator management. One generic implementation
// per verb (invite, list, change role, remove, transfer ownership)
// reused across exams, courses, and blueprint_templates via small
// adapter functions that supply the resource-specific table names and
// access resolver.
//
// Routes registered by registerCollaboratorRoutes() below; that
// function is called from app.go alongside the existing module
// registrations.

func (a *App) registerCollaboratorRoutes(mux *http.ServeMux) {
	// Exams
	mux.HandleFunc("GET /api/v1/exams/{id}/collaborators",
		a.handleListExamCollaborators)
	mux.HandleFunc("POST /api/v1/exams/{id}/collaborators",
		a.handleInviteExamCollaborator)
	mux.HandleFunc("PATCH /api/v1/exam-collaborators/{collabId}",
		a.handleUpdateExamCollaborator)
	mux.HandleFunc("DELETE /api/v1/exam-collaborators/{collabId}",
		a.handleRemoveExamCollaborator)
	mux.HandleFunc("PATCH /api/v1/exams/{id}/transfer-ownership",
		a.handleTransferExamOwnership)

	// Courses
	mux.HandleFunc("GET /api/v1/courses/{id}/collaborators",
		a.handleListCourseCollaborators)
	mux.HandleFunc("POST /api/v1/courses/{id}/collaborators",
		a.handleInviteCourseCollaborator)
	mux.HandleFunc("PATCH /api/v1/course-collaborators/{collabId}",
		a.handleUpdateCourseCollaborator)
	mux.HandleFunc("DELETE /api/v1/course-collaborators/{collabId}",
		a.handleRemoveCourseCollaborator)
	mux.HandleFunc("PATCH /api/v1/courses/{id}/transfer-ownership",
		a.handleTransferCourseOwnership)

	// Blueprint templates
	mux.HandleFunc("GET /api/v1/blueprint-templates/{id}/collaborators",
		a.handleListBlueprintCollaborators)
	mux.HandleFunc("POST /api/v1/blueprint-templates/{id}/collaborators",
		a.handleInviteBlueprintCollaborator)
	mux.HandleFunc("PATCH /api/v1/blueprint-template-collaborators/{collabId}",
		a.handleUpdateBlueprintCollaborator)
	mux.HandleFunc("DELETE /api/v1/blueprint-template-collaborators/{collabId}",
		a.handleRemoveBlueprintCollaborator)
	mux.HandleFunc("PATCH /api/v1/blueprint-templates/{id}/transfer-ownership",
		a.handleTransferBlueprintOwnership)
}

// resourceSpec captures the bits that differ between exam / course /
// blueprint collaboration. Everything else is shared.
type resourceSpec struct {
	label                 string // user-facing noun
	parentTable           string // exams, courses, blueprint_templates
	collabTable           string // exam_collaborators, ...
	parentFKColumn        string // exam_id, course_id, template_id
	auditPrefix           string // "exams", "courses", "blueprint_templates"
	requireAccess         func(w http.ResponseWriter, r *http.Request, parentID string, action collabdomain.AccessAction) bool
	moduleSpec            collabmodule.ResourceSpec
	resolveAccessByCollab func(ctx context.Context, collabID string) (parentID string, tenantID string, err error)
}

func (a *App) examSpec() resourceSpec {
	return resourceSpec{
		label:          "exam",
		parentTable:    "exams",
		collabTable:    "exam_collaborators",
		parentFKColumn: "exam_id",
		auditPrefix:    "exams",
		requireAccess:  a.requireExamAccess,
		moduleSpec:     collabmodule.ResourceSpec{ParentTable: "exams", CollabTable: "exam_collaborators", ParentFKColumn: "exam_id"},
		resolveAccessByCollab: func(ctx context.Context, collabID string) (string, string, error) {
			return collabmodule.ResolveCollaboratorParent(ctx, a.db, collabmodule.ResourceSpec{ParentTable: "exams", CollabTable: "exam_collaborators", ParentFKColumn: "exam_id"}, collabID)
		},
	}
}

func (a *App) courseSpec() resourceSpec {
	return resourceSpec{
		label:          "course",
		parentTable:    "courses",
		collabTable:    "course_collaborators",
		parentFKColumn: "course_id",
		auditPrefix:    "courses",
		requireAccess:  a.requireCourseAccess,
		moduleSpec:     collabmodule.ResourceSpec{ParentTable: "courses", CollabTable: "course_collaborators", ParentFKColumn: "course_id"},
		resolveAccessByCollab: func(ctx context.Context, collabID string) (string, string, error) {
			return collabmodule.ResolveCollaboratorParent(ctx, a.db, collabmodule.ResourceSpec{ParentTable: "courses", CollabTable: "course_collaborators", ParentFKColumn: "course_id"}, collabID)
		},
	}
}

func (a *App) blueprintSpec() resourceSpec {
	return resourceSpec{
		label:          "blueprint template",
		parentTable:    "blueprint_templates",
		collabTable:    "blueprint_template_collaborators",
		parentFKColumn: "template_id",
		auditPrefix:    "blueprint_templates",
		requireAccess:  a.requireBlueprintAccess,
		moduleSpec:     collabmodule.ResourceSpec{ParentTable: "blueprint_templates", CollabTable: "blueprint_template_collaborators", ParentFKColumn: "template_id"},
		resolveAccessByCollab: func(ctx context.Context, collabID string) (string, string, error) {
			return collabmodule.ResolveCollaboratorParent(ctx, a.db, collabmodule.ResourceSpec{ParentTable: "blueprint_templates", CollabTable: "blueprint_template_collaborators", ParentFKColumn: "template_id"}, collabID)
		},
	}
}

// --- Generic implementations ---

func (a *App) listCollaborators(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	parentID := r.PathValue("id")
	if parentID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Resource ID is required", r)
		return
	}
	if !spec.requireAccess(w, r, parentID, ActionRead) {
		return
	}

	list, err := collabmodule.ListCollaborators(r.Context(), a.db, spec.moduleSpec, parentID)
	if err != nil {
		a.logger.Error("list collaborators failed", "error", err, "label", spec.label)
		writeErrorJSON(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load collaborators", r)
		return
	}
	collabs := list.Collaborators

	// Frontend ShareDialog reads { owner, collaborators } directly. We
	// also keep `data` (legacy) so older callers keep working until
	// they migrate.
	var ownerJSON any
	if list.Owner != nil {
		ownerJSON = map[string]any{
			"id":          list.Owner.ID,
			"userId":      list.Owner.UserID,
			"displayName": list.Owner.DisplayName,
			"email":       list.Owner.Email,
			"role":        "owner",
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"owner":         ownerJSON,
		"collaborators": collabs,
		"data":          collabs,
	})
}

func (a *App) inviteCollaborator(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	parentID := r.PathValue("id")
	if parentID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Resource ID is required", r)
		return
	}
	if !spec.requireAccess(w, r, parentID, ActionManage) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	var req struct {
		UserID string `json:"userId"`
		Role   string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.UserID = strings.TrimSpace(req.UserID)
	req.Role = strings.TrimSpace(req.Role)
	fields := map[string]string{}
	if req.UserID == "" {
		fields["userId"] = "userId is required"
	}
	if req.Role != "editor" && req.Role != "viewer" {
		fields["role"] = "role must be 'editor' or 'viewer'"
	}
	if len(fields) > 0 {
		writeValidationError(w, fields, r)
		return
	}

	// Verify the invitee belongs to the same tenant
	inTenant, _ := collabmodule.IsUserActiveTenantMember(r.Context(), a.db, tenantID, req.UserID)
	if !inTenant {
		writeValidationError(w, map[string]string{
			"userId": "User is not a member of this tenant",
		}, r)
		return
	}

	// Cannot invite the owner — they already have full access
	ownerID, _ := collabmodule.LoadOwnerID(r.Context(), a.db, spec.moduleSpec, parentID)
	if ownerID == req.UserID {
		writeValidationError(w, map[string]string{
			"userId": "User is already the owner of this resource",
		}, r)
		return
	}

	auth := AuthFromContext(r.Context())
	id, err := collabmodule.InviteCollaborator(r.Context(), a.db, spec.moduleSpec, collabmodule.InviteCollaboratorInput{TenantID: tenantID, ParentID: parentID, UserID: req.UserID, Role: req.Role, InvitedBy: auth.UserID})
	if err != nil {
		a.logger.Error("invite collaborator failed", "error", err, "label", spec.label)
		writeErrorJSON(w, http.StatusInternalServerError, "invite_failed",
			"Could not invite collaborator", r)
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID,
		spec.auditPrefix+".collaborator_invited", spec.label, parentID, r)
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "role": req.Role})
}

func (a *App) updateCollaborator(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	collabID := r.PathValue("collabId")
	if collabID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Collaborator ID is required", r)
		return
	}
	parentID, _, err := spec.resolveAccessByCollab(r.Context(), collabID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Collaborator not found", r)
		return
	}
	// Updating a role is a manage action
	if !spec.requireAccess(w, r, parentID, ActionManage) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	var req struct {
		Role string `json:"role"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	if req.Role != "editor" && req.Role != "viewer" {
		writeValidationError(w, map[string]string{"role": "role must be 'editor' or 'viewer'"}, r)
		return
	}
	if err := collabmodule.UpdateCollaboratorRole(r.Context(), a.db, spec.moduleSpec, collabID, req.Role); err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "update_failed",
			"Could not update collaborator", r)
		return
	}

	auth := AuthFromContext(r.Context())
	tenantID := a.RequireEffectiveTenant(w, r)
	a.audit(r.Context(), &tenantID, auth.UserID,
		spec.auditPrefix+".collaborator_role_changed", spec.label, parentID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": collabID, "role": req.Role})
}

// removeCollaborator handles two distinct cases:
//
//  1. Manage actor removes someone (anyone but the owner)
//  2. The collaborator removes themselves ("leave"). This is allowed
//     even without manage permission — leaving is always self-permitted.
//
// Owner cannot be removed via this path; they must transfer ownership
// first. There's no row in the collaborators table for the owner, so
// this case never arises naturally.
func (a *App) removeCollaborator(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	collabID := r.PathValue("collabId")
	if collabID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Collaborator ID is required", r)
		return
	}
	parentID, tenantID, err := spec.resolveAccessByCollab(r.Context(), collabID)
	if err != nil {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Collaborator not found", r)
		return
	}

	auth := AuthFromContext(r.Context())
	// Determine if this is a self-leave or an admin removal
	collabUserID, _ := collabmodule.LoadCollaboratorUserID(r.Context(), a.db, spec.moduleSpec, collabID)

	isSelfLeave := collabUserID == auth.UserID
	if !isSelfLeave {
		if !spec.requireAccess(w, r, parentID, ActionManage) {
			return
		}
	}
	if !a.RequireCSRF(w, r) {
		return
	}

	removed, err := collabmodule.RemoveCollaborator(r.Context(), a.db, spec.moduleSpec, collabID)
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "remove_failed",
			"Could not remove collaborator", r)
		return
	}
	if !removed {
		writeErrorJSON(w, http.StatusNotFound, "not_found", "Collaborator not found", r)
		return
	}

	auditAction := spec.auditPrefix + ".collaborator_removed"
	if isSelfLeave {
		auditAction = spec.auditPrefix + ".collaborator_left"
	}
	a.audit(r.Context(), &tenantID, auth.UserID, auditAction, spec.label, parentID, r)
	writeJSON(w, http.StatusOK, map[string]any{"id": collabID, "status": "removed"})
}

// transferOwnership atomically reassigns ownership to a new user. The
// old owner is automatically demoted to `editor` so they don't lose
// access entirely (per ADR-0009 anti-self-lockout). Tenant admin can
// also force-transfer (e.g. teacher resignation).
//
// In one transaction:
//  1. Verify caller is current owner OR tenant admin
//  2. Verify newOwner is in the same tenant
//  3. UPDATE parent_table SET owner_user_id = newOwner
//  4. DELETE FROM collab_table WHERE user_id = newOwner  (was collaborator → no longer needed)
//  5. INSERT INTO collab_table for old owner as editor (skip if old owner == new owner)
//  6. Audit
func (a *App) transferOwnership(w http.ResponseWriter, r *http.Request, spec resourceSpec) {
	parentID := r.PathValue("id")
	if parentID == "" {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Resource ID is required", r)
		return
	}
	// We use ActionManage since only the owner (or admin) can transfer.
	// The require* helper already enforces this.
	if !spec.requireAccess(w, r, parentID, ActionManage) {
		return
	}
	if !a.RequireCSRF(w, r) {
		return
	}
	tenantID := a.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	var req struct {
		NewOwnerID string `json:"newOwnerId"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErrorJSON(w, http.StatusBadRequest, "invalid_request", "Invalid body", r)
		return
	}
	req.NewOwnerID = strings.TrimSpace(req.NewOwnerID)
	if req.NewOwnerID == "" {
		writeValidationError(w, map[string]string{"newOwnerId": "newOwnerId is required"}, r)
		return
	}

	// New owner must be in the same tenant
	inTenant, _ := collabmodule.IsUserActiveTenantMember(r.Context(), a.db, tenantID, req.NewOwnerID)
	if !inTenant {
		writeValidationError(w, map[string]string{
			"newOwnerId": "New owner is not a member of this tenant",
		}, r)
		return
	}

	auth := AuthFromContext(r.Context())
	oldOwnerID, changed, err := collabmodule.TransferOwnership(r.Context(), a.db, spec.moduleSpec, collabmodule.TransferOwnershipInput{TenantID: tenantID, ParentID: parentID, NewOwnerID: req.NewOwnerID, ActorUserID: auth.UserID})
	if err != nil {
		writeErrorJSON(w, http.StatusInternalServerError, "transfer_failed",
			"Could not finalize transfer", r)
		return
	}
	if !changed {
		writeJSON(w, http.StatusOK, map[string]any{
			"id": parentID, "ownerId": oldOwnerID, "status": "no_change",
		})
		return
	}

	a.audit(r.Context(), &tenantID, auth.UserID,
		spec.auditPrefix+".ownership_transferred", spec.label, parentID, r)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":      parentID,
		"ownerId": req.NewOwnerID,
		"status":  "transferred",
	})
}

// --- Adapter handlers per resource type (thin wrappers) ---

func (a *App) handleListExamCollaborators(w http.ResponseWriter, r *http.Request) {
	a.listCollaborators(w, r, a.examSpec())
}
func (a *App) handleInviteExamCollaborator(w http.ResponseWriter, r *http.Request) {
	a.inviteCollaborator(w, r, a.examSpec())
}
func (a *App) handleUpdateExamCollaborator(w http.ResponseWriter, r *http.Request) {
	a.updateCollaborator(w, r, a.examSpec())
}
func (a *App) handleRemoveExamCollaborator(w http.ResponseWriter, r *http.Request) {
	a.removeCollaborator(w, r, a.examSpec())
}
func (a *App) handleTransferExamOwnership(w http.ResponseWriter, r *http.Request) {
	a.transferOwnership(w, r, a.examSpec())
}

func (a *App) handleListCourseCollaborators(w http.ResponseWriter, r *http.Request) {
	a.listCollaborators(w, r, a.courseSpec())
}
func (a *App) handleInviteCourseCollaborator(w http.ResponseWriter, r *http.Request) {
	a.inviteCollaborator(w, r, a.courseSpec())
}
func (a *App) handleUpdateCourseCollaborator(w http.ResponseWriter, r *http.Request) {
	a.updateCollaborator(w, r, a.courseSpec())
}
func (a *App) handleRemoveCourseCollaborator(w http.ResponseWriter, r *http.Request) {
	a.removeCollaborator(w, r, a.courseSpec())
}
func (a *App) handleTransferCourseOwnership(w http.ResponseWriter, r *http.Request) {
	a.transferOwnership(w, r, a.courseSpec())
}

func (a *App) handleListBlueprintCollaborators(w http.ResponseWriter, r *http.Request) {
	a.listCollaborators(w, r, a.blueprintSpec())
}
func (a *App) handleInviteBlueprintCollaborator(w http.ResponseWriter, r *http.Request) {
	a.inviteCollaborator(w, r, a.blueprintSpec())
}
func (a *App) handleUpdateBlueprintCollaborator(w http.ResponseWriter, r *http.Request) {
	a.updateCollaborator(w, r, a.blueprintSpec())
}
func (a *App) handleRemoveBlueprintCollaborator(w http.ResponseWriter, r *http.Request) {
	a.removeCollaborator(w, r, a.blueprintSpec())
}
func (a *App) handleTransferBlueprintOwnership(w http.ResponseWriter, r *http.Request) {
	a.transferOwnership(w, r, a.blueprintSpec())
}

const (
	ActionRead   = collabdomain.ActionRead
	ActionWrite  = collabdomain.ActionWrite
	ActionManage = collabdomain.ActionManage
	ActionDelete = collabdomain.ActionDelete
)

// CollabRole is the granted role on a resource.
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
// roleAccess maps a role to its action set. Centralized here so the
// access matrix stays in one place.
func roleAccess(role collabdomain.Role) collabdomain.ResourceAccess {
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
) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || examID == "" || auth == nil || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
	}

	return collabmodule.ResolveExamAccess(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, examID)
}

// resolveCourseAccess: same shape as exam, no subject fallback.
func (a *App) resolveCourseAccess(
	ctx context.Context, tenantID string, auth *AuthContext, courseID string,
) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || courseID == "" || auth == nil || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
	}
	return collabmodule.ResolveCourseAccess(ctx, a.db, tenantID, collabmodule.AuthContext{UserID: auth.UserID, Roles: auth.Roles}, courseID)
}

// resolveBlueprintAccess: blueprint_templates only. exam_blueprints
// inherit access from their parent exam — see resolveExamAccess.
func (a *App) resolveBlueprintAccess(
	ctx context.Context, tenantID string, auth *AuthContext, templateID string,
) (collabdomain.ResourceAccess, error) {
	if tenantID == "" || templateID == "" || auth == nil || auth.UserID == "" {
		return collabdomain.ResourceAccess{}, nil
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
	w http.ResponseWriter, r *http.Request, examID string, action collabdomain.AccessAction,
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
	w http.ResponseWriter, r *http.Request, courseID string, action collabdomain.AccessAction,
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
	w http.ResponseWriter, r *http.Request, templateID string, action collabdomain.AccessAction,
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
	access collabdomain.ResourceAccess, action collabdomain.AccessAction, resourceLabel string,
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
) map[string]collabdomain.ResourceAccess {
	out := make(map[string]collabdomain.ResourceAccess, len(examIDs))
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
