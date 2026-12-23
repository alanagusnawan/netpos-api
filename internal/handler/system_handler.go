package handler

import (
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/netpos/kasir-api/internal/middleware"
	"github.com/shopspring/decimal"
)

type SystemHandler struct {
	pool *pgxpool.Pool
}

func NewSystemHandler(pool *pgxpool.Pool) *SystemHandler {
	return &SystemHandler{pool: pool}
}

// ProfitLoss godoc
// @Summary      Profit & Loss Report
// @Tags         Reports
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/reports/profit-loss [get]
func (h *SystemHandler) ProfitLoss(c *fiber.Ctx) error {
	var revenue, expense decimal.Decimal
	_ = h.pool.QueryRow(c.Context(), `SELECT COALESCE(SUM(total), 0) FROM transactions WHERE status = 'completed'`).Scan(&revenue)
	_ = h.pool.QueryRow(c.Context(), `SELECT COALESCE(SUM(amount), 0) FROM expenses`).Scan(&expense)
	return c.JSON(fiber.Map{
		"revenue":    revenue,
		"expenses":   expense,
		"net_profit": revenue.Sub(expense),
	})
}

// ListFixedAssets godoc
// @Summary      List Fixed Assets
// @Tags         Accounting
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/fixed-assets [get]
func (h *SystemHandler) ListFixedAssets(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, asset_code, name, purchase_cost, COALESCE(residual_value, purchase_cost) AS current_value FROM fixed_assets ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID           int64           `json:"id"`
		AssetCode    string          `json:"asset_code"`
		Name         string          `json:"name"`
		PurchaseCost decimal.Decimal `json:"purchase_cost"`
		CurrentValue decimal.Decimal `json:"current_value"`
	}
	out := make([]item, 0)
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.AssetCode, &it.Name, &it.PurchaseCost, &it.CurrentValue) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

func (h *SystemHandler) CreateFixedAsset(c *fiber.Ctx) error {
	var body struct {
		AssetCode        string          `json:"asset_code"`
		Name             string          `json:"name"`
		PurchaseCost     decimal.Decimal `json:"purchase_cost"`
		ResidualValue    decimal.Decimal `json:"current_value"`
		UsefulLifeMonths int             `json:"useful_life_months"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	if body.AssetCode == "" || body.Name == "" || !body.PurchaseCost.IsPositive() {
		return c.Status(400).JSON(fiber.Map{"error": "asset_code, name, dan purchase_cost > 0 wajib diisi"})
	}
	if body.UsefulLifeMonths <= 0 {
		body.UsefulLifeMonths = 12
	}
	var id int64
	err := h.pool.QueryRow(c.Context(),
		`INSERT INTO fixed_assets (asset_code, name, purchase_date, purchase_cost, residual_value, useful_life_months)
		 VALUES ($1, $2, CURRENT_DATE, $3, $4, $5) RETURNING id`,
		body.AssetCode, body.Name, body.PurchaseCost, body.ResidualValue, body.UsefulLifeMonths,
	).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *SystemHandler) UpdateFixedAsset(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid id"})
	}
	var body struct {
		AssetCode     string          `json:"asset_code"`
		Name          string          `json:"name"`
		PurchaseCost  decimal.Decimal `json:"purchase_cost"`
		ResidualValue decimal.Decimal `json:"current_value"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	_, err = h.pool.Exec(c.Context(),
		`UPDATE fixed_assets SET asset_code=$1, name=$2, purchase_cost=$3, residual_value=$4 WHERE id=$5`,
		body.AssetCode, body.Name, body.PurchaseCost, body.ResidualValue, id,
	)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *SystemHandler) DeleteFixedAsset(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid id"})
	}
	_, err = h.pool.Exec(c.Context(), `DELETE FROM fixed_assets WHERE id=$1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

// ListNotifications godoc
// @Summary      List Notifications
// @Tags         System
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/notifications [get]
func (h *SystemHandler) ListNotifications(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, title, message, is_read FROM notifications ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID      int64  `json:"id"`
		Title   string `json:"title"`
		Message string `json:"message"`
		IsRead  bool   `json:"is_read"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Title, &it.Message, &it.IsRead) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListAuditLogs godoc
// @Summary      List Audit Logs
// @Tags         System
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/audit-logs [get]
func (h *SystemHandler) ListAuditLogs(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, action, entity_type, COALESCE(entity_id, 0) FROM audit_logs ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID        int64  `json:"id"`
		Action    string `json:"action"`
		TableName string `json:"table_name"`
		RecordID  int64  `json:"record_id"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Action, &it.TableName, &it.RecordID) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListFeatureFlags godoc
// @Summary      List Feature Flags
// @Tags         System
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/feature-flags [get]
func (h *SystemHandler) ListFeatureFlags(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, code, default_enabled FROM feature_flags ORDER BY code ASC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID        int64  `json:"id"`
		Key       string `json:"key"`
		IsEnabled bool   `json:"is_enabled"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Key, &it.IsEnabled) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// MarkNotificationRead marks a single notification as read.
func (h *SystemHandler) MarkNotificationRead(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid notification id"})
	}
	tag, err := h.pool.Exec(c.Context(), `UPDATE notifications SET is_read = TRUE WHERE id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "notification not found"})
	}
	return c.JSON(fiber.Map{"status": "ok"})
}

// MarkAllNotificationsRead marks all unread notifications as read.
func (h *SystemHandler) MarkAllNotificationsRead(c *fiber.Ctx) error {
	if _, err := h.pool.Exec(c.Context(), `UPDATE notifications SET is_read = TRUE WHERE is_read = FALSE`); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "ok"})
}

// ToggleFeatureFlag updates default_enabled or is_active for a feature flag by code.
func (h *SystemHandler) ToggleFeatureFlag(c *fiber.Ctx) error {
	code := strings.TrimSpace(c.Params("code"))
	if code == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid feature flag code"})
	}
	var body struct {
		Enabled  *bool `json:"enabled"`
		IsActive *bool `json:"is_active"`
	}
	if err := c.BodyParser(&body); err != nil || (body.Enabled == nil && body.IsActive == nil) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "enabled atau is_active wajib diisi"})
	}
	tag, err := h.pool.Exec(c.Context(), `
		UPDATE feature_flags
		SET default_enabled = COALESCE($1, default_enabled),
		    is_active = COALESCE($2, is_active)
		WHERE code = $3
	`, body.Enabled, body.IsActive, code)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "feature flag not found"})
	}
	return c.JSON(fiber.Map{"status": "ok"})
}

// ListStockAdjustmentRequests lists stock adjustment approval requests.
func (h *SystemHandler) ListStockAdjustmentRequests(c *fiber.Ctx) error {
	limit, offset := parsePagination(c, 20, 100)
	status := strings.TrimSpace(c.Query("status", ""))
	rows, err := h.pool.Query(c.Context(), `
		SELECT r.id, r.request_no, r.product_id, p.name, r.warehouse_id, w.name,
		       r.current_qty, r.requested_qty, r.difference, r.status, COALESCE(r.note, '')
		FROM stock_adjustment_requests r
		JOIN products p ON p.id = r.product_id
		JOIN warehouses w ON w.id = r.warehouse_id
		WHERE ($1 = '' OR r.status = $1)
		ORDER BY r.id DESC
		LIMIT $2 OFFSET $3
	`, status, limit, offset)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type item struct {
		ID           int64  `json:"id"`
		RequestNo    string `json:"request_no"`
		ProductID    int64  `json:"product_id"`
		ProductName  string `json:"product_name"`
		WarehouseID  int64  `json:"warehouse_id"`
		Warehouse    string `json:"warehouse_name"`
		CurrentQty   int    `json:"current_qty"`
		RequestedQty int    `json:"requested_qty"`
		Difference   int    `json:"difference"`
		Status       string `json:"status"`
		Note         string `json:"note"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.RequestNo, &it.ProductID, &it.ProductName, &it.WarehouseID, &it.Warehouse,
			&it.CurrentQty, &it.RequestedQty, &it.Difference, &it.Status, &it.Note) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ApproveStockAdjustment approves and executes a pending stock adjustment request atomically.
func (h *SystemHandler) ApproveStockAdjustment(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request id"})
	}
	userID, _ := c.Locals("user_id").(int64)

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var productID, warehouseID int64
	var reqQty, diff int
	err = tx.QueryRow(c.Context(), `
		UPDATE stock_adjustment_requests
		SET status = 'executed',
		    approved_by = NULLIF($2, 0),
		    approved_at = NOW(),
		    executed_at = NOW()
		WHERE id = $1 AND status = 'pending'
		RETURNING product_id, warehouse_id, requested_qty, difference
	`, id, userID).Scan(&productID, &warehouseID, &reqQty, &diff)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "request tidak ditemukan atau sudah diproses"})
	}

	if _, err := tx.Exec(c.Context(), `
		INSERT INTO inventory (product_id, warehouse_id, stock)
		VALUES ($1, $2, $3)
		ON CONFLICT (product_id, warehouse_id)
		DO UPDATE SET stock = $3, updated_at = NOW()
	`, productID, warehouseID, reqQty); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if _, err := tx.Exec(c.Context(), `
		INSERT INTO stock_movements (product_id, warehouse_id, qty, stock_before, stock_after, type, reference_type, reference_id, note, created_by)
		VALUES ($1, $2, $3, $4, $5, 'adjustment', 'stock_adjustment_request', $6, 'Approved stock adjustment', NULLIF($7, 0))
	`, productID, warehouseID, diff, reqQty-diff, reqQty, id, userID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "executed"})
}

// RejectStockAdjustment rejects a pending stock adjustment request with a reason.
func (h *SystemHandler) RejectStockAdjustment(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request id"})
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.BodyParser(&body)
	userID, _ := c.Locals("user_id").(int64)

	tag, err := h.pool.Exec(c.Context(), `
		UPDATE stock_adjustment_requests
		SET status = 'rejected',
		    approved_by = NULLIF($2, 0),
		    approved_at = NOW(),
		    rejection_reason = $3
		WHERE id = $1 AND status = 'pending'
	`, id, userID, strings.TrimSpace(body.Reason))
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "request tidak ditemukan atau sudah diproses"})
	}
	return c.JSON(fiber.Map{"status": "rejected"})
}

// ListPriceChangeRequests lists price change approval requests.
func (h *SystemHandler) ListPriceChangeRequests(c *fiber.Ctx) error {
	limit, offset := parsePagination(c, 20, 100)
	status := strings.TrimSpace(c.Query("status", ""))
	rows, err := h.pool.Query(c.Context(), `
		SELECT r.id, r.request_no, r.product_id, p.name, r.field_name,
		       COALESCE(r.old_value, 0), r.new_value, r.status, COALESCE(r.reason, '')
		FROM price_change_requests r
		JOIN products p ON p.id = r.product_id
		WHERE ($1 = '' OR r.status = $1)
		ORDER BY r.id DESC
		LIMIT $2 OFFSET $3
	`, status, limit, offset)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type item struct {
		ID          int64           `json:"id"`
		RequestNo   string          `json:"request_no"`
		ProductID   int64           `json:"product_id"`
		ProductName string          `json:"product_name"`
		FieldName   string          `json:"field_name"`
		OldValue    decimal.Decimal `json:"old_value"`
		NewValue    decimal.Decimal `json:"new_value"`
		Status      string          `json:"status"`
		Reason      string          `json:"reason"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.RequestNo, &it.ProductID, &it.ProductName, &it.FieldName,
			&it.OldValue, &it.NewValue, &it.Status, &it.Reason) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ApprovePriceChange approves and applies a pending price change request atomically.
func (h *SystemHandler) ApprovePriceChange(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request id"})
	}
	userID, _ := c.Locals("user_id").(int64)

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var productID int64
	var fieldName string
	var newValue decimal.Decimal
	err = tx.QueryRow(c.Context(), `
		UPDATE price_change_requests
		SET status = 'executed', approved_by = NULLIF($2, 0), approved_at = NOW(), executed_at = NOW()
		WHERE id = $1 AND status = 'pending'
		RETURNING product_id, field_name, new_value
	`, id, userID).Scan(&productID, &fieldName, &newValue)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "request tidak ditemukan atau sudah diproses"})
	}

	var updateQuery string
	switch fieldName {
	case "price":
		updateQuery = `UPDATE products SET price = $1, updated_at = NOW() WHERE id = $2`
	case "cost":
		updateQuery = `UPDATE products SET cost = $1, updated_at = NOW() WHERE id = $2`
	case "member_price":
		updateQuery = `UPDATE products SET member_price = $1, updated_at = NOW() WHERE id = $2`
	case "wholesale_price":
		updateQuery = `UPDATE products SET wholesale_price = $1, updated_at = NOW() WHERE id = $2`
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "field_name tidak valid"})
	}

	if _, err := tx.Exec(c.Context(), updateQuery, newValue, productID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "executed"})
}

// RejectPriceChange rejects a pending price change request.
func (h *SystemHandler) RejectPriceChange(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request id"})
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.BodyParser(&body)
	userID, _ := c.Locals("user_id").(int64)

	tag, err := h.pool.Exec(c.Context(), `
		UPDATE price_change_requests
		SET status = 'rejected', approved_by = NULLIF($2, 0), approved_at = NOW(), rejection_reason = $3
		WHERE id = $1 AND status = 'pending'
	`, id, userID, strings.TrimSpace(body.Reason))
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "request tidak ditemukan atau sudah diproses"})
	}
	return c.JSON(fiber.Map{"status": "rejected"})
}

// ListRolePermissions returns all RBAC permissions and their assigned roles.
func (h *SystemHandler) ListRolePermissions(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT p.code, COALESCE(p.description, p.code), COALESCE(rp.role::text, '')
		FROM permissions p
		LEFT JOIN role_permissions rp ON rp.permission_id = p.id
		ORDER BY p.code ASC
	`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type item struct {
		Code string `json:"code"`
		Name string `json:"name"`
		Role string `json:"role"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.Code, &it.Name, &it.Role) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// UpdateRolePermission grants or revokes a permission for a role in DB and in-memory cache.
func (h *SystemHandler) UpdateRolePermission(c *fiber.Ctx) error {
	var body struct {
		Role       string `json:"role"`
		Permission string `json:"permission"`
		Allowed    bool   `json:"allowed"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	role := strings.ToLower(strings.TrimSpace(body.Role))
	perm := strings.TrimSpace(body.Permission)
	switch role {
	case "cashier":
		role = "kasir"
	case "warehouse":
		role = "gudang"
	case "admin", "owner", "manager", "kasir", "gudang":
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "role tidak valid"})
	}
	if perm == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "permission wajib diisi"})
	}

	var permID int64
	if err := h.pool.QueryRow(c.Context(), `SELECT id FROM permissions WHERE code = $1`, perm).Scan(&permID); err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "permission tidak ditemukan"})
	}

	if body.Allowed {
		if _, err := h.pool.Exec(c.Context(), `
			INSERT INTO role_permissions (role, permission_id)
			VALUES ($1::user_role, $2)
			ON CONFLICT DO NOTHING
		`, role, permID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	} else {
		if _, err := h.pool.Exec(c.Context(), `
			DELETE FROM role_permissions WHERE role = $1::user_role AND permission_id = $2
		`, role, permID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	middleware.SetRolePermission(role, perm, body.Allowed)
	return c.JSON(fiber.Map{"status": "ok", "role": role, "permission": perm, "allowed": body.Allowed})
}

// TestWebhook enqueues a dispatch_webhook job into job_queue for active webhook endpoints.
func (h *SystemHandler) TestWebhook(c *fiber.Ctx) error {
	var body struct {
		Event string `json:"event"`
	}
	_ = c.BodyParser(&body)
	event := strings.TrimSpace(body.Event)
	if event == "" {
		event = "webhook.test"
	}
	var jobID int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO job_queue (job_type, payload, status)
		VALUES ('dispatch_webhook', jsonb_build_object('event', $1::text), 'pending')
		RETURNING id
	`, event).Scan(&jobID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusAccepted).JSON(fiber.Map{"job_id": jobID, "event": event})
}
