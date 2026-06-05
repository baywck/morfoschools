package exams

import (
	"morfoschools/backend/internal/platform/httpx"
	"net/http"
	"strconv"
	"strings"
)

func (h *Handler) handleListStimuli(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	auth := h.deps.AuthFromContext(r)

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	lifecycle := httpx.QueryString(r, "lifecycle", "shared")
	// Default to "shared" so the library page does not return private
	// exam_scoped rows. Privileged values:
	//   lifecycle=all          — tenant admins only
	//   lifecycle=exam_scoped  — must include parentExamId AND have
	//                            read access to that parent exam
	//   lifecycle=archived     — owner-or-admin readable; non-owners get
	//                            an empty list rather than other tenants'
	//                            archived stimuli
	parentExamID := httpx.QueryString(r, "parentExamId", "")

	switch lifecycle {
	case "all":
		if !h.deps.IsTenantAdmin(auth) {
			h.deps.WriteError(w, http.StatusForbidden, "forbidden",
				"lifecycle=all is restricted to tenant admins", r)
			return
		}
	case "exam_scoped":
		if parentExamID == "" {
			h.deps.WriteError(w, http.StatusBadRequest, "invalid_request",
				"lifecycle=exam_scoped requires parentExamId", r)
			return
		}
		if !h.deps.RequireExamAccess(w, r, parentExamID, ActionRead) {
			return
		}
	case "archived":
		// Allowed only to tenant admins; otherwise users could enumerate
		// other teachers' archived stimuli. Owners can still see their
		// own archives via the dedicated owner filter (future).
		if !h.deps.IsTenantAdmin(auth) {
			h.deps.WriteError(w, http.StatusForbidden, "forbidden",
				"lifecycle=archived is restricted to tenant admins", r)
			return
		}
	case "shared", "":
		lifecycle = "shared"
	default:
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request",
			"lifecycle must be shared/exam_scoped/archived/all", r)
		return
	}

	var (
		whereParts []string
		args       []any
		idx        int
	)
	add := func(clause string, val any) {
		idx++
		whereParts = append(whereParts, strings.Replace(clause, "$$", "$"+strconv.Itoa(idx), 1))
		args = append(args, val)
	}
	add("tenant_id = $$", tenantID)
	switch lifecycle {
	case "all":
		// no filter beyond tenant_id
	default:
		add("lifecycle = $$", lifecycle)
	}
	if parentExamID != "" {
		add("parent_exam_id = $$", parentExamID)
	}
	if search != "" {
		add("title ILIKE $$", "%"+search+"%")
	}

	whereClause := ""
	if len(whereParts) > 0 {
		whereClause = " WHERE " + strings.Join(whereParts, " AND ")
	}

	var total int
	if err := h.deps.DB.QueryRowContext(r.Context(),
		"SELECT COUNT(*) FROM stimuli"+whereClause, args...,
	).Scan(&total); err != nil {
		h.deps.Logger.Error("count stimuli failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load stimuli", r)
		return
	}

	idx++
	limitArg := "$" + strconv.Itoa(idx)
	idx++
	offsetArg := "$" + strconv.Itoa(idx)
	args = append(args, p.PageSize, p.Offset)

	rows, err := h.deps.DB.QueryContext(r.Context(),
		`SELECT s.id::text, s.owner_user_id::text, COALESCE(u.display_name, ''),
		        s.type, s.title, s.content, s.source, s.lifecycle,
		        COALESCE(s.parent_exam_id::text, ''), s.usage_count,
		        s.created_at::text, s.updated_at::text
		   FROM stimuli s
		   LEFT JOIN users u ON u.id = s.owner_user_id`+whereClause+
			` ORDER BY s.updated_at DESC LIMIT `+limitArg+` OFFSET `+offsetArg, args...,
	)
	if err != nil {
		h.deps.Logger.Error("list stimuli failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "lookup_failed",
			"Could not load stimuli", r)
		return
	}
	defer rows.Close()

	out := make([]stimulusRow, 0)
	for rows.Next() {
		var s stimulusRow
		var parentRaw string
		if err := rows.Scan(&s.ID, &s.OwnerUserID, &s.OwnerName,
			&s.Type, &s.Title, &s.Content, &s.Source, &s.Lifecycle,
			&parentRaw, &s.UsageCount, &s.CreatedAt, &s.UpdatedAt); err == nil {
			if parentRaw != "" {
				p := parentRaw
				s.ParentExamID = &p
			}
			out = append(out, s)
		}
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(out, p, total))
}

func (h *Handler) handleGetStimulus(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "exams:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	id := r.PathValue("id")
	auth := h.deps.AuthFromContext(r)

	var s stimulusRow
	var parentRaw string
	err := h.deps.DB.QueryRowContext(r.Context(), `
		SELECT s.id::text, s.owner_user_id::text, COALESCE(u.display_name, ''),
		       s.type, s.title, s.content, s.source, s.lifecycle,
		       COALESCE(s.parent_exam_id::text, ''), s.usage_count,
		       s.created_at::text, s.updated_at::text
		  FROM stimuli s
		  LEFT JOIN users u ON u.id = s.owner_user_id
		 WHERE s.id = $1 AND s.tenant_id = $2`,
		id, tenantID,
	).Scan(&s.ID, &s.OwnerUserID, &s.OwnerName,
		&s.Type, &s.Title, &s.Content, &s.Source, &s.Lifecycle,
		&parentRaw, &s.UsageCount, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Stimulus not found", r)
		return
	}

	// Lifecycle-aware privacy gate. Shared library entries are visible
	// to anyone with exams:read in the tenant. exam_scoped requires read
	// access on the parent exam (otherwise the per-exam private content
	// would leak via direct ID lookups). Archived is owner-or-admin only.
	switch s.Lifecycle {
	case "shared":
		// allowed
	case "exam_scoped":
		if parentRaw == "" {
			// Defensive: exam_scoped without parent should never happen,
			// but if data drift produced it, deny rather than leak.
			h.deps.WriteError(w, http.StatusNotFound, "not_found", "Stimulus not found", r)
			return
		}
		if !h.deps.RequireExamAccess(w, r, parentRaw, ActionRead) {
			return
		}
	case "archived":
		if !h.deps.IsTenantAdmin(auth) && (auth.UserID != s.OwnerUserID) {
			h.deps.WriteError(w, http.StatusNotFound, "not_found", "Stimulus not found", r)
			return
		}
	}
	if parentRaw != "" {
		s.ParentExamID = &parentRaw
	}
	h.deps.WriteJSON(w, http.StatusOK, s)
}
