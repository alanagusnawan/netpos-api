package handler

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	rows, err := h.pool.Query(c.Context(), `SELECT id, action, table_name, COALESCE(record_id, 0) FROM audit_logs ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
