package handler

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type SupplyChainHandler struct {
	pool *pgxpool.Pool
}

func NewSupplyChainHandler(pool *pgxpool.Pool) *SupplyChainHandler {
	return &SupplyChainHandler{pool: pool}
}

// CreateSalesDoc godoc
// @Summary      Create Sales Document
// @Tags         Wholesale
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Sales document & items"
// @Success      201   {object}  model.IDResponse
// @Security     BearerAuth
// @Router       /api/sales-documents [post]
func (h *SupplyChainHandler) CreateSalesDoc(c *fiber.Ctx) error {
	var body struct {
		DocType     string          `json:"doc_type"`
		CustomerID  int64           `json:"customer_id"`
		WarehouseID int64           `json:"warehouse_id"`
		Total       decimal.Decimal `json:"total"`
		Note        string          `json:"note"`
		Items       []struct {
			ProductID int64           `json:"product_id"`
			Qty       int             `json:"qty"`
			UnitPrice decimal.Decimal `json:"unit_price"`
			Discount  decimal.Decimal `json:"discount"`
		} `json:"items"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	if body.DocType == "" {
		body.DocType = "sales_order"
	}
	if body.DocType != "quotation" && body.DocType != "sales_order" {
		return c.Status(400).JSON(fiber.Map{"error": "doc_type must be quotation or sales_order"})
	}
	if body.CustomerID <= 0 {
		return c.Status(400).JSON(fiber.Map{"error": "customer_id is required"})
	}
	var customerExists bool
	if err := h.pool.QueryRow(c.Context(),
		`SELECT EXISTS(SELECT 1 FROM customers WHERE id = $1 AND is_active)`,
		body.CustomerID).Scan(&customerExists); err != nil || !customerExists {
		return c.Status(400).JSON(fiber.Map{"error": "customer not found"})
	}
	if body.WarehouseID <= 0 {
		_ = h.pool.QueryRow(c.Context(),
			`SELECT id FROM warehouses WHERE is_active ORDER BY is_default DESC, id LIMIT 1`).Scan(&body.WarehouseID)
	}
	if body.WarehouseID <= 0 {
		return c.Status(400).JSON(fiber.Map{"error": "warehouse is required"})
	}

	subtotal := decimal.Zero
	for _, item := range body.Items {
		if item.ProductID <= 0 || item.Qty <= 0 {
			return c.Status(400).JSON(fiber.Map{"error": "each item needs product_id and qty > 0"})
		}
		if item.UnitPrice.IsNegative() || item.Discount.IsNegative() {
			return c.Status(400).JSON(fiber.Map{"error": "item price/discount cannot be negative"})
		}
		line := item.UnitPrice.Mul(decimal.NewFromInt(int64(item.Qty))).Sub(item.Discount)
		subtotal = subtotal.Add(line)
	}
	total := body.Total
	if !total.IsPositive() {
		total = subtotal
	}

	userID, _ := c.Locals("user_id").(int64)
	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer tx.Rollback(c.Context())

	var docNo string
	if err := tx.QueryRow(c.Context(), `SELECT next_sequence('customer_order')`).Scan(&docNo); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	var id int64
	err = tx.QueryRow(c.Context(), `
		INSERT INTO sales_documents
			(doc_no, doc_type, customer_id, warehouse_id, created_by, subtotal, total, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id
	`, docNo, body.DocType, body.CustomerID, body.WarehouseID, userID,
		subtotal, total, body.Note).Scan(&id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	for i, item := range body.Items {
		var name, sku string
		var unitID int64
		if err := tx.QueryRow(c.Context(), `
			SELECT name, sku, COALESCE(unit_id, 1) FROM products
			WHERE id = $1 AND deleted_at IS NULL
		`, item.ProductID).Scan(&name, &sku, &unitID); err != nil {
			return c.Status(400).JSON(fiber.Map{"error": "product not found for item"})
		}
		line := item.UnitPrice.Mul(decimal.NewFromInt(int64(item.Qty))).Sub(item.Discount)
		if _, err := tx.Exec(c.Context(), `
			INSERT INTO sales_document_items
				(doc_id, product_id, product_name, sku, unit_id, qty, unit_price,
				 discount, subtotal, sort_order)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		`, id, item.ProductID, name, sku, unitID, item.Qty, item.UnitPrice,
			item.Discount, line, i); err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
	}

	if err := tx.Commit(c.Context()); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(201).JSON(fiber.Map{
		"id":       id,
		"doc_no":   docNo,
		"subtotal": subtotal,
		"total":    total,
	})
}

// UpdateSalesDocStatus godoc
// @Summary      Update Sales Document Status
// @Tags         Wholesale
// @Accept       json
// @Produce      json
// @Param        id    path      int                     true  "Document ID"
// @Param        body  body      map[string]interface{}  true  "New status"
// @Success      200   {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/sales-documents/{id}/status [post]
func (h *SupplyChainHandler) UpdateSalesDocStatus(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	userID, _ := c.Locals("user_id").(int64)

	var res interface{ RowsAffected() int64 }
	var err error
	switch body.Status {
	case "sent":
		res, err = h.pool.Exec(c.Context(), `
			UPDATE sales_documents SET status = 'sent', sent_at = NOW(), updated_at = NOW()
			WHERE id = $1`, id)
	case "approved":
		res, err = h.pool.Exec(c.Context(), `
			UPDATE sales_documents
			SET status = 'approved', approved_at = NOW(), approved_by = $2, updated_at = NOW()
			WHERE id = $1`, id, userID)
	case "cancelled":
		res, err = h.pool.Exec(c.Context(), `
			UPDATE sales_documents SET status = 'cancelled', updated_at = NOW() WHERE id = $1`, id)
	default:
		return c.Status(400).JSON(fiber.Map{"error": "status must be sent, approved, or cancelled"})
	}
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	if res.RowsAffected() == 0 {
		return c.Status(404).JSON(fiber.Map{"error": "sales document not found"})
	}
	return c.JSON(fiber.Map{"status": body.Status})
}

// PickFulfillment godoc
// @Summary      Pick Fulfillment Task
// @Tags         Wholesale
// @Produce      json
// @Param        id   path      int  true  "Task ID"
// @Success      200  {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/fulfillment/{id}/pick [post]
func (h *SupplyChainHandler) PickFulfillment(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	userID, _ := c.Locals("user_id").(int64)
	tag, err := h.pool.Exec(c.Context(), `
		UPDATE fulfillment_tasks
		SET status = 'picking',
		    assigned_to = COALESCE(assigned_to, $2),
		    claimed_at = COALESCE(claimed_at, NOW()),
		    updated_at = NOW()
		WHERE id = $1 AND status IN ('pending', 'picking')
	`, id, userID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	if tag.RowsAffected() == 0 {
		return c.Status(404).JSON(fiber.Map{"error": "task not found or already processed"})
	}
	return c.JSON(fiber.Map{"status": "picking"})
}

// HandoverFulfillment godoc
// @Summary      Handover Fulfillment Task
// @Tags         Wholesale
// @Produce      json
// @Param        id   path      int  true  "Task ID"
// @Success      200  {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/fulfillment/{id}/handover [post]
func (h *SupplyChainHandler) HandoverFulfillment(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	userID, _ := c.Locals("user_id").(int64)
	tag, err := h.pool.Exec(c.Context(), `
		UPDATE fulfillment_tasks
		SET status = 'handed_over',
		    handed_over_at = NOW(),
		    handed_over_by = $2,
		    updated_at = NOW()
		WHERE id = $1 AND status IN ('pending', 'picking', 'ready')
	`, id, userID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	if tag.RowsAffected() == 0 {
		return c.Status(404).JSON(fiber.Map{"error": "task not found or already handed over"})
	}
	return c.JSON(fiber.Map{"status": "handed_over"})
}

// PayAR godoc
// @Summary      Pay Accounts Receivable (Tempo)
// @Tags         Wholesale
// @Accept       json
// @Produce      json
// @Param        id    path      int                     true  "Transaction ID"
// @Param        body  body      map[string]interface{}  true  "Amount"
// @Success      200   {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/ar/{id}/pay [post]
func (h *SupplyChainHandler) PayAR(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Amount decimal.Decimal `json:"amount"`
	}
	if err := c.BodyParser(&body); err != nil || !body.Amount.IsPositive() {
		return c.Status(400).JSON(fiber.Map{"error": "valid amount is required"})
	}
	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer tx.Rollback(c.Context())

	var custID *int64
	err = tx.QueryRow(c.Context(), `
		UPDATE transactions
		SET paid_amount = COALESCE(paid_amount, 0) + $1,
		    payment_status = CASE WHEN COALESCE(paid_amount, 0) + $1 >= total THEN 'paid'::payment_status ELSE 'partial'::payment_status END
		WHERE id = $2
		RETURNING customer_id
	`, body.Amount, id).Scan(&custID)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	if custID != nil && *custID > 0 {
		_, _ = tx.Exec(c.Context(), `UPDATE customers SET current_debt = GREATEST(0, COALESCE(current_debt, 0) - $1) WHERE id = $2`, body.Amount, *custID)
	}
	if err := tx.Commit(c.Context()); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "paid"})
}

// ListReturns godoc
// @Summary      List Returns
// @Tags         Transactions
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/returns [get]
func (h *SupplyChainHandler) ListReturns(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, return_no, COALESCE(transaction_id, 0), total_refund, type::text FROM returns ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer rows.Close()
	type item struct {
		ID            int64           `json:"id"`
		ReturnNo      string          `json:"return_no"`
		TransactionID int64           `json:"transaction_id"`
		TotalRefund   decimal.Decimal `json:"total_refund"`
		Status        string          `json:"status"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.ReturnNo, &it.TransactionID, &it.TotalRefund, &it.Status) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListStockMovements godoc
// @Summary      List Stock Movements
// @Tags         Inventory
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/stock-movements [get]
func (h *SupplyChainHandler) ListStockMovements(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT m.id, m.product_id, p.name, m.warehouse_id, w.name, m.type::text, m.qty,
		       COALESCE(m.reference_type,''), m.stock_before, m.stock_after,
		       COALESCE(m.note, ''), m.created_at
		FROM stock_movements m
		JOIN products p ON p.id = m.product_id
		JOIN warehouses w ON w.id = m.warehouse_id
		ORDER BY m.id DESC
		LIMIT 50
	`)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer rows.Close()
	type item struct {
		ID            int64     `json:"id"`
		ProductID     int64     `json:"product_id"`
		ProductName   string    `json:"product_name"`
		WarehouseID   int64     `json:"warehouse_id"`
		WarehouseName string    `json:"warehouse_name"`
		MovementType  string    `json:"movement_type"`
		Qty           int       `json:"qty"`
		ReferenceType string    `json:"reference_type"`
		StockBefore   int       `json:"stock_before"`
		StockAfter    int       `json:"stock_after"`
		Note          string    `json:"note"`
		CreatedAt     time.Time `json:"created_at"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.ProductID, &it.ProductName, &it.WarehouseID, &it.WarehouseName, &it.MovementType, &it.Qty, &it.ReferenceType, &it.StockBefore, &it.StockAfter, &it.Note, &it.CreatedAt) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListDeliveryRoutes godoc
// @Summary      List Delivery Routes
// @Tags         Wholesale
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/delivery-routes [get]
func (h *SupplyChainHandler) ListDeliveryRoutes(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, route_no, status::text FROM delivery_routes ORDER BY id DESC LIMIT 50`)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer rows.Close()
	type item struct {
		ID      int64  `json:"id"`
		RouteNo string `json:"route_no"`
		Status  string `json:"status"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.RouteNo, &it.Status) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}
