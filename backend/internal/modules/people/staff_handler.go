package people

import (
	"net/http"
	"strconv"
	"strings"

	"morfoschools/backend/internal/platform/httpx"
)

func (h *Handler) RegisterStaffRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/staff", h.handleListStaff)
	mux.HandleFunc("POST /api/v1/staff", h.handleCreateStaff)
	mux.HandleFunc("PATCH /api/v1/staff/{id}", h.handleUpdateStaff)
	mux.HandleFunc("PATCH /api/v1/staff/{id}/archive", h.handleArchiveStaff)
	mux.HandleFunc("PATCH /api/v1/staff/{id}/restore", h.handleRestoreStaff)
}

func (h *Handler) handleListStaff(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "users:read") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}

	p := httpx.ParsePagination(r)
	search := httpx.QueryString(r, "search", "")
	status := httpx.QueryString(r, "status", "")

	countQuery := `SELECT COUNT(*) FROM staff_profiles sp JOIN users u ON u.id = sp.user_id WHERE sp.tenant_id = $1`
	countArgs := []any{tenantID}
	argIdx := 2

	if search != "" {
		countQuery += ` AND (u.display_name ILIKE $` + strconv.Itoa(argIdx) + ` OR u.email ILIKE $` + strconv.Itoa(argIdx) + `)`
		countArgs = append(countArgs, "%"+search+"%")
		argIdx++
	}
	if status != "" {
		countQuery += ` AND sp.status = $` + strconv.Itoa(argIdx)
		countArgs = append(countArgs, status)
		argIdx++
	}

	var total int
	if err := h.deps.DB.QueryRowContext(r.Context(), countQuery, countArgs...).Scan(&total); err != nil {
		h.deps.Logger.Error("count staff failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "staff_lookup_failed", "Could not load staff", r)
		return
	}

	query := `SELECT sp.id, sp.user_id, u.email, u.display_name, sp.employee_id, sp.department, sp.position, sp.status, sp.created_at
		FROM staff_profiles sp JOIN users u ON u.id = sp.user_id
		WHERE sp.tenant_id = $1`
	args := []any{tenantID}
	argIdx = 2

	if search != "" {
		query += ` AND (u.display_name ILIKE $` + strconv.Itoa(argIdx) + ` OR u.email ILIKE $` + strconv.Itoa(argIdx) + `)`
		args = append(args, "%"+search+"%")
		argIdx++
	}
	if status != "" {
		query += ` AND sp.status = $` + strconv.Itoa(argIdx)
		args = append(args, status)
		argIdx++
	}

	query += ` ORDER BY sp.created_at DESC LIMIT $` + strconv.Itoa(argIdx) + ` OFFSET $` + strconv.Itoa(argIdx+1)
	args = append(args, p.PageSize, p.Offset)

	rows, err := h.deps.DB.QueryContext(r.Context(), query, args...)
	if err != nil {
		h.deps.Logger.Error("list staff failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "staff_lookup_failed", "Could not load staff", r)
		return
	}
	defer rows.Close()

	type StaffRow struct {
		ID          string  `json:"id"`
		UserID      string  `json:"userId"`
		Email       string  `json:"email"`
		DisplayName string  `json:"displayName"`
		EmployeeID  *string `json:"employeeId"`
		Department  *string `json:"department"`
		Position    *string `json:"position"`
		Status      string  `json:"status"`
		CreatedAt   string  `json:"createdAt"`
	}

	var staff []StaffRow
	for rows.Next() {
		var s StaffRow
		if err := rows.Scan(&s.ID, &s.UserID, &s.Email, &s.DisplayName, &s.EmployeeID, &s.Department, &s.Position, &s.Status, &s.CreatedAt); err != nil {
			h.deps.Logger.Error("scan staff failed", "error", err)
			continue
		}
		staff = append(staff, s)
	}

	h.deps.WriteJSON(w, http.StatusOK, httpx.NewPaginatedResponse(staff, p, total))
}

func (h *Handler) handleCreateStaff(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	var req struct {
		UserID     string `json:"userId"`
		EmployeeID string `json:"employeeId"`
		Department string `json:"department"`
		Position   string `json:"position"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	fields := map[string]string{}
	if strings.TrimSpace(req.UserID) == "" {
		fields["userId"] = "User ID is required"
	}
	if len(fields) > 0 {
		h.deps.WriteValidation(w, fields, r)
		return
	}

	var userExists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM tenant_memberships WHERE tenant_id = $1 AND user_id = $2)`,
		tenantID, req.UserID,
	).Scan(&userExists)
	if !userExists {
		h.deps.WriteValidation(w, map[string]string{"userId": "User not found in this tenant"}, r)
		return
	}

	var alreadyExists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM staff_profiles WHERE tenant_id = $1 AND user_id = $2)`,
		tenantID, req.UserID,
	).Scan(&alreadyExists)
	if alreadyExists {
		h.deps.WriteValidation(w, map[string]string{"userId": "User is already registered as staff"}, r)
		return
	}

	var staffID string
	err := h.deps.DB.QueryRowContext(r.Context(),
		`INSERT INTO staff_profiles (tenant_id, user_id, employee_id, department, position, status)
		 VALUES ($1, $2, NULLIF($3,''), NULLIF($4,''), NULLIF($5,''), 'active') RETURNING id`,
		tenantID, req.UserID, strings.TrimSpace(req.EmployeeID), strings.TrimSpace(req.Department), strings.TrimSpace(req.Position),
	).Scan(&staffID)
	if err != nil {
		h.deps.Logger.Error("insert staff failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "create_failed", "Could not create staff", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "staff.create", "staff", staffID)

	h.deps.WriteJSON(w, http.StatusCreated, map[string]any{"id": staffID, "userId": req.UserID, "status": "active"})
}

func (h *Handler) handleUpdateStaff(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	staffID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM staff_profiles WHERE id = $1 AND tenant_id = $2)`,
		staffID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Staff not found", r)
		return
	}

	var req struct {
		EmployeeID *string `json:"employeeId"`
		Department *string `json:"department"`
		Position   *string `json:"position"`
		Status     *string `json:"status"`
	}
	if err := readJSON(r, &req); err != nil {
		h.deps.WriteError(w, http.StatusBadRequest, "invalid_request", "Invalid request body", r)
		return
	}

	if req.EmployeeID != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE staff_profiles SET employee_id = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.EmployeeID), staffID)
	}
	if req.Department != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE staff_profiles SET department = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.Department), staffID)
	}
	if req.Position != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE staff_profiles SET position = NULLIF($1,''), updated_at = now() WHERE id = $2`, strings.TrimSpace(*req.Position), staffID)
	}
	if req.Status != nil {
		_, _ = h.deps.DB.ExecContext(r.Context(), `UPDATE staff_profiles SET status = $1, updated_at = now() WHERE id = $2`, *req.Status, staffID)
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "staff.update", "staff", staffID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": staffID, "status": "updated"})
}

func (h *Handler) handleArchiveStaff(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	staffID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM staff_profiles WHERE id = $1 AND tenant_id = $2)`,
		staffID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Staff not found", r)
		return
	}

	userID, _ := h.deps.UserIDForProfile(r.Context(), h.deps.DB, "staff_profiles", staffID)

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive staff", r)
		return
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(r.Context(),
		`UPDATE staff_profiles SET status = 'archived', updated_at = now() WHERE id = $1`, staffID,
	); err != nil {
		h.deps.Logger.Error("archive staff failed", "error", err)
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive staff", r)
		return
	}

	cascaded, err := h.deps.CascadeArchiveUserIfOrphan(r.Context(), tx, userID)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive staff", r)
		return
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "archive_failed", "Could not archive staff", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "staff.archive", "staff", staffID)
	if cascaded {
		h.deps.Audit(r, &tenantID, auth.UserID, "users.archive_cascade", "user", userID)
	}

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{
		"status":       "archived",
		"userArchived": cascaded,
	})
}

func (h *Handler) handleRestoreStaff(w http.ResponseWriter, r *http.Request) {
	if !h.deps.RequirePermission(w, r, "users:write") {
		return
	}
	tenantID := h.deps.RequireEffectiveTenant(w, r)
	if tenantID == "" {
		return
	}
	if !h.deps.RequireCSRF(w, r) {
		return
	}

	staffID := r.PathValue("id")
	var exists bool
	_ = h.deps.DB.QueryRowContext(r.Context(),
		`SELECT EXISTS(SELECT 1 FROM staff_profiles WHERE id = $1 AND tenant_id = $2)`,
		staffID, tenantID,
	).Scan(&exists)
	if !exists {
		h.deps.WriteError(w, http.StatusNotFound, "not_found", "Staff not found", r)
		return
	}

	userID, _ := h.deps.UserIDForProfile(r.Context(), h.deps.DB, "staff_profiles", staffID)

	tx, err := h.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore staff", r)
		return
	}
	defer tx.Rollback()

	if err := h.deps.RestoreProfile(r.Context(), tx, "staff_profiles", staffID, "active"); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore staff", r)
		return
	}
	resolved, taken, err := h.deps.RestoreUser(r.Context(), tx, userID, "")
	if err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore staff", r)
		return
	}
	if taken {
		h.deps.WriteValidation(w, map[string]string{
			"email": "Email " + resolved + " is already in use. Restore the user account manually with a new email first.",
		}, r)
		return
	}
	if err := tx.Commit(); err != nil {
		h.deps.WriteError(w, http.StatusInternalServerError, "restore_failed", "Could not restore staff", r)
		return
	}

	auth := h.deps.AuthFromContext(r)
	h.deps.Audit(r, &tenantID, auth.UserID, "staff.restore", "staff", staffID)

	h.deps.WriteJSON(w, http.StatusOK, map[string]any{"id": staffID, "status": "active"})
}
