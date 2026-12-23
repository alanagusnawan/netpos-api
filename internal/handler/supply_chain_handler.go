package handler

import (
	"fmt"
	"strconv"
	"strings"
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
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var docNo string
	if err := tx.QueryRow(c.Context(), `SELECT next_sequence('customer_order')`).Scan(&docNo); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	var id int64
	err = tx.QueryRow(c.Context(), `
		INSERT INTO sales_documents
			(doc_no, doc_type, customer_id, warehouse_id, created_by, subtotal, total, note)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING id
	`, docNo, body.DocType, body.CustomerID, body.WarehouseID, userID,
		subtotal, total, body.Note).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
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
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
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
		return internalError(c, "terjadi kesalahan pada server", err)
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
		return internalError(c, "terjadi kesalahan pada server", err)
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
		return internalError(c, "terjadi kesalahan pada server", err)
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
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid transaction id"})
	}
	var body struct {
		Amount decimal.Decimal `json:"amount"`
	}
	if err := c.BodyParser(&body); err != nil || !body.Amount.IsPositive() {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "valid amount is required"})
	}
	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var custID *int64
	err = tx.QueryRow(c.Context(), `
		UPDATE transactions
		SET paid_amount = COALESCE(paid_amount, 0) + $1,
		    payment_status = CASE WHEN COALESCE(paid_amount, 0) + $1 >= total THEN 'paid'::payment_status ELSE 'partial'::payment_status END
		WHERE id = $2 AND payment_status <> 'paid'::payment_status
		RETURNING customer_id
	`, body.Amount, id).Scan(&custID)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "transaksi tidak ditemukan atau sudah lunas"})
	}
	if custID != nil && *custID > 0 {
		if _, err := tx.Exec(c.Context(), `UPDATE customers SET current_debt = GREATEST(0, COALESCE(current_debt, 0) - $1) WHERE id = $2`, body.Amount, *custID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}
	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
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
		return internalError(c, "terjadi kesalahan pada server", err)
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
		return internalError(c, "terjadi kesalahan pada server", err)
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
		return internalError(c, "terjadi kesalahan pada server", err)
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

// CreateReturn processes a customer sales return/refund and restores warehouse stock atomically.
func (h *SupplyChainHandler) CreateReturn(c *fiber.Ctx) error {
	var body struct {
		TransactionID int64  `json:"transaction_id"`
		WarehouseID   int64  `json:"warehouse_id"`
		Type          string `json:"type"`
		Reason        string `json:"reason"`
		Items         []struct {
			ProductID int64           `json:"product_id"`
			Qty       int             `json:"qty"`
			UnitPrice decimal.Decimal `json:"unit_price"`
		} `json:"items"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	if body.TransactionID <= 0 || len(body.Items) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "transaction_id dan minimal 1 item retur wajib diisi"})
	}
	if body.WarehouseID <= 0 {
		body.WarehouseID = 1
	}
	retType := strings.ToLower(strings.TrimSpace(body.Type))
	if retType == "" {
		retType = "refund"
	}
	switch retType {
	case "refund", "exchange", "store_credit":
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "type retur tidak valid (refund/exchange/store_credit)"})
	}

	totalRefund := decimal.Zero
	for _, it := range body.Items {
		if it.ProductID <= 0 || it.Qty <= 0 || it.UnitPrice.IsNegative() {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "setiap item retur harus memiliki product_id > 0, qty > 0, dan unit_price >= 0"})
		}
		totalRefund = totalRefund.Add(it.UnitPrice.Mul(decimal.NewFromInt(int64(it.Qty))))
	}

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var txStatus string
	if err := tx.QueryRow(c.Context(), `SELECT status::text FROM transactions WHERE id = $1`, body.TransactionID).Scan(&txStatus); err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "transaksi tidak ditemukan"})
	}
	if txStatus != "completed" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "hanya transaksi completed yang dapat diretur"})
	}

	userID, _ := c.Locals("user_id").(int64)
	retNo := fmt.Sprintf("RET-%d-%d", body.TransactionID, time.Now().UnixNano()%100000)

	var retID int64
	err = tx.QueryRow(c.Context(), `
		INSERT INTO returns (return_no, source, transaction_id, type, reason, total_refund, processed_by)
		VALUES ($1, 'customer'::return_source, $2, $3::return_type, $4, $5, NULLIF($6, 0))
		RETURNING id
	`, retNo, body.TransactionID, retType, body.Reason, totalRefund, userID).Scan(&retID)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	for _, it := range body.Items {
		if _, err := tx.Exec(c.Context(), `
			INSERT INTO return_items (return_id, product_id, qty, refund_amount)
			VALUES ($1, $2, $3, $4)
		`, retID, it.ProductID, it.Qty, it.UnitPrice.Mul(decimal.NewFromInt(int64(it.Qty)))); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		var stockAfter int
		if err := tx.QueryRow(c.Context(), `
			INSERT INTO inventory (product_id, warehouse_id, stock)
			VALUES ($1, $2, $3)
			ON CONFLICT (product_id, warehouse_id)
			DO UPDATE SET stock = inventory.stock + $3, updated_at = NOW()
			RETURNING stock
		`, it.ProductID, body.WarehouseID, it.Qty).Scan(&stockAfter); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		if _, err := tx.Exec(c.Context(), `
			INSERT INTO stock_movements (product_id, warehouse_id, qty, stock_before, stock_after, type, reference_type, reference_id, note, created_by)
			VALUES ($1, $2, $3, $4, $5, 'return_in', 'return', $6, $7, NULLIF($8, 0))
		`, it.ProductID, body.WarehouseID, it.Qty, stockAfter-it.Qty, stockAfter, retID, body.Reason, userID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"id":           retID,
		"return_no":    retNo,
		"total_refund": totalRefund,
	})
}

// ListAP lists outstanding supplier payables from purchase orders.
func (h *SupplyChainHandler) ListAP(c *fiber.Ctx) error {
	limit, offset := parsePagination(c, 20, 100)
	rows, err := h.pool.Query(c.Context(), `
		SELECT po.id, po.po_number, po.supplier_id, s.name,
		       po.total,
		       COALESCE((SELECT SUM(spa.amount) FROM supplier_payment_allocations spa WHERE spa.po_id = po.id), 0) AS paid_amount,
		       po.status::text, po.created_at
		FROM purchase_orders po
		JOIN suppliers s ON s.id = po.supplier_id
		WHERE po.status <> 'cancelled'
		ORDER BY po.id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type item struct {
		ID           int64           `json:"id"`
		PONumber     string          `json:"po_number"`
		SupplierID   int64           `json:"supplier_id"`
		SupplierName string          `json:"supplier_name"`
		Total        decimal.Decimal `json:"total"`
		PaidAmount   decimal.Decimal `json:"paid_amount"`
		Status       string          `json:"status"`
		CreatedAt    time.Time       `json:"created_at"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.PONumber, &it.SupplierID, &it.SupplierName, &it.Total, &it.PaidAmount, &it.Status, &it.CreatedAt) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// PayAP records a supplier payment allocated to a purchase order atomically.
func (h *SupplyChainHandler) PayAP(c *fiber.Ctx) error {
	poID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || poID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid purchase order id"})
	}
	var body struct {
		Amount      decimal.Decimal `json:"amount"`
		Method      string          `json:"method"`
		ReferenceNo string          `json:"reference_no"`
		Note        string          `json:"note"`
	}
	if err := c.BodyParser(&body); err != nil || !body.Amount.IsPositive() {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "valid amount is required"})
	}
	method := strings.ToLower(strings.TrimSpace(body.Method))
	if method == "" {
		method = "transfer"
	}
	if !validPaymentMethods[method] {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid payment method"})
	}

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var supplierID int64
	if err := tx.QueryRow(c.Context(), `
		SELECT supplier_id FROM purchase_orders WHERE id = $1 AND status <> 'cancelled'
	`, poID).Scan(&supplierID); err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "purchase order not found"})
	}

	userID, _ := c.Locals("user_id").(int64)
	payNo := fmt.Sprintf("AP-%d-%d", poID, time.Now().UnixNano()%100000)

	var payID int64
	if err := tx.QueryRow(c.Context(), `
		INSERT INTO supplier_payments (payment_no, supplier_id, amount, method, reference_no, paid_by, note)
		VALUES ($1, $2, $3, $4::payment_method, $5, NULLIF($6, 0), $7)
		RETURNING id
	`, payNo, supplierID, body.Amount, method, body.ReferenceNo, userID, body.Note).Scan(&payID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if _, err := tx.Exec(c.Context(), `
		INSERT INTO supplier_payment_allocations (payment_id, po_id, amount)
		VALUES ($1, $2, $3)
	`, payID, poID, body.Amount); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"id":         payID,
		"payment_no": payNo,
		"status":     "paid",
	})
}

// CreateDeliveryRoute creates a multi-stop delivery route with transaction stops atomically.
func (h *SupplyChainHandler) CreateDeliveryRoute(c *fiber.Ctx) error {
	var body struct {
		RouteDate      string  `json:"route_date"`
		DriverID       *int64  `json:"driver_id"`
		VehicleInfo    string  `json:"vehicle_info"`
		Note           string  `json:"note"`
		TransactionIDs []int64 `json:"transaction_ids"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	if len(body.TransactionIDs) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "minimal 1 transaction_id wajib diisi"})
	}
	routeDate := strings.TrimSpace(body.RouteDate)
	if routeDate == "" {
		routeDate = time.Now().Format("2006-01-02")
	}

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	userID, _ := c.Locals("user_id").(int64)
	routeNo := fmt.Sprintf("RTE-%s-%d", strings.ReplaceAll(routeDate, "-", ""), time.Now().UnixNano()%100000)

	var routeID int64
	if err := tx.QueryRow(c.Context(), `
		INSERT INTO delivery_routes (route_no, route_date, driver_id, vehicle_info, total_stops, note, created_by)
		VALUES ($1, $2::date, $3, $4, $5, $6, NULLIF($7, 0))
		RETURNING id
	`, routeNo, routeDate, body.DriverID, body.VehicleInfo, len(body.TransactionIDs), body.Note, userID).Scan(&routeID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	for idx, txID := range body.TransactionIDs {
		if txID <= 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "transaction_id tidak valid"})
		}
		if _, err := tx.Exec(c.Context(), `
			INSERT INTO delivery_stops (route_id, transaction_id, sequence)
			VALUES ($1, $2, $3)
		`, routeID, txID, idx+1); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": routeID, "route_no": routeNo})
}

// UpdateDeliveryRouteStatus updates the status of a delivery route.
func (h *SupplyChainHandler) UpdateDeliveryRouteStatus(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid route id"})
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	status := strings.ToLower(strings.TrimSpace(body.Status))
	switch status {
	case "planned", "in_transit", "completed", "cancelled":
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "status tidak valid (planned/in_transit/completed/cancelled)"})
	}

	tag, err := h.pool.Exec(c.Context(), `
		UPDATE delivery_routes
		SET status = $2::text,
		    started_at = CASE WHEN $2::text = 'in_transit' AND started_at IS NULL THEN NOW() ELSE started_at END,
		    completed_at = CASE WHEN $2::text = 'completed' AND completed_at IS NULL THEN NOW() ELSE completed_at END
		WHERE id = $1
	`, id, status)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "delivery route not found"})
	}
	return c.JSON(fiber.Map{"status": status})
}

// UpdateDeliveryStopStatus updates a single stop's delivery status.
func (h *SupplyChainHandler) UpdateDeliveryStopStatus(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid stop id"})
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	status := strings.ToLower(strings.TrimSpace(body.Status))
	switch status {
	case "pending", "delivered", "failed", "skipped":
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "status stop tidak valid (pending/delivered/failed/skipped)"})
	}
	tag, err := h.pool.Exec(c.Context(), `UPDATE delivery_stops SET status = $2 WHERE id = $1`, id, status)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "delivery stop not found"})
	}
	return c.JSON(fiber.Map{"status": status})
}

// ListDeliveryStops lists all stops for a given delivery route.
func (h *SupplyChainHandler) ListDeliveryStops(c *fiber.Ctx) error {
	routeID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || routeID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid route id"})
	}
	rows, err := h.pool.Query(c.Context(), `
		SELECT ds.id, ds.route_id, ds.transaction_id, COALESCE(t.invoice_no, ''), ds.sequence, ds.status
		FROM delivery_stops ds
		LEFT JOIN transactions t ON t.id = ds.transaction_id
		WHERE ds.route_id = $1
		ORDER BY ds.sequence ASC
	`, routeID)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type stop struct {
		ID            int64  `json:"id"`
		RouteID       int64  `json:"route_id"`
		TransactionID int64  `json:"transaction_id"`
		InvoiceNo     string `json:"invoice_no"`
		Sequence      int    `json:"sequence"`
		Status        string `json:"status"`
	}
	var out []stop
	for rows.Next() {
		var s stop
		if rows.Scan(&s.ID, &s.RouteID, &s.TransactionID, &s.InvoiceNo, &s.Sequence, &s.Status) == nil {
			out = append(out, s)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}
