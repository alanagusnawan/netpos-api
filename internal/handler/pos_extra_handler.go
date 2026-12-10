package handler

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type POSExtraHandler struct {
	pool *pgxpool.Pool
}

func NewPOSExtraHandler(pool *pgxpool.Pool) *POSExtraHandler {
	return &POSExtraHandler{pool: pool}
}

// HoldTransaction godoc
// @Summary      Hold Transaction
// @Tags         Transactions
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Cart data"
// @Success      201   {object}  model.IDResponse
// @Security     BearerAuth
// @Router       /api/transactions/hold [post]
func (h *POSExtraHandler) HoldTransaction(c *fiber.Ctx) error {
	var body struct {
		StoreID      int64                  `json:"store_id"`
		CustomerName string                 `json:"customer_name"`
		Note         string                 `json:"note"`
		CartData     map[string]interface{} `json:"cart_data"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	if body.StoreID <= 0 {
		body.StoreID = 1
	}
	if body.CartData == nil {
		body.CartData = map[string]interface{}{}
	}
	if body.Note != "" {
		body.CartData["note"] = body.Note
	}
	raw, _ := json.Marshal(body.CartData)
	userID, _ := c.Locals("user_id").(int64)
	if userID <= 0 {
		userID = 1
	}
	holdNo := fmt.Sprintf("HOLD-%d-%d", userID, time.Now().UnixNano())
	var id int64
	err := h.pool.QueryRow(c.Context(), `
		INSERT INTO held_transactions (hold_no, cashier_id, store_id, label, cart_data, expires_at, status)
		VALUES ($1, $2, $3, $4, $5::jsonb, NOW() + INTERVAL '1 day', 'held') RETURNING id
	`, holdNo, userID, body.StoreID, body.CustomerName, string(raw)).Scan(&id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(201).JSON(fiber.Map{"id": id, "hold_no": holdNo})
}

// ListHeld godoc
// @Summary      List Held Transactions
// @Tags         Transactions
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/transactions/held [get]
func (h *POSExtraHandler) ListHeld(c *fiber.Ctx) error {
	_, _ = h.pool.Exec(c.Context(), `
		DELETE FROM held_transactions
		WHERE status = 'held' AND expires_at IS NOT NULL AND expires_at <= NOW()
	`)
	rows, err := h.pool.Query(c.Context(), `
		SELECT id, COALESCE(label,''), COALESCE(cart_data->>'note',''), cart_data
		FROM held_transactions
		WHERE status = 'held' AND (expires_at IS NULL OR expires_at > NOW())
		ORDER BY id DESC LIMIT 50
	`)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer rows.Close()
	type item struct {
		ID           int64           `json:"id"`
		CustomerName string          `json:"customer_name"`
		Note         string          `json:"note"`
		CartData     json.RawMessage `json:"cart_data"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.CustomerName, &it.Note, &it.CartData) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListGiftCards godoc
// @Summary      List Gift Cards
// @Tags         Customers
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/gift-cards [get]
func (h *POSExtraHandler) ListGiftCards(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, code, initial_balance, balance, is_active FROM gift_cards ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer rows.Close()
	type item struct {
		ID             int64           `json:"id"`
		Code           string          `json:"code"`
		InitialBalance decimal.Decimal `json:"initial_balance"`
		CurrentBalance decimal.Decimal `json:"current_balance"`
		IsActive       bool            `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Code, &it.InitialBalance, &it.CurrentBalance, &it.IsActive) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// PublicProducts godoc
// @Summary      Public Catalog (Customer App)
// @Tags         Public
// @Produce      json
// @Param        limit   query     int  false  "Limit"
// @Param        offset  query     int  false  "Offset"
// @Success      200     {object}  map[string]interface{}
// @Router       /api/public/products [get]
func (h *POSExtraHandler) PublicProducts(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	rows, err := h.pool.Query(c.Context(), `
		SELECT id, sku, name, price, stock
		FROM products
		WHERE deleted_at IS NULL AND is_active = TRUE
		ORDER BY id DESC LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer rows.Close()
	type item struct {
		ID    int64           `json:"id"`
		SKU   string          `json:"sku"`
		Name  string          `json:"name"`
		Price decimal.Decimal `json:"price"`
		Stock int             `json:"stock"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.SKU, &it.Name, &it.Price, &it.Stock) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}
