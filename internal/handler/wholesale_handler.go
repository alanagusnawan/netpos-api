package handler

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type WholesaleHandler struct {
	pool *pgxpool.Pool
}

func NewWholesaleHandler(pool *pgxpool.Pool) *WholesaleHandler {
	return &WholesaleHandler{pool: pool}
}

// ListSalesDocs godoc
// @Summary      List Sales Documents
// @Description  Menampilkan daftar quotation / sales order (mode grosir/hybrid)
// @Tags         Wholesale
// @Produce      json
// @Param        limit   query     int  false  "Limit"
// @Param        offset  query     int  false  "Offset"
// @Success      200     {object}  map[string]interface{}
// @Failure      500     {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/sales-documents [get]
func (h *WholesaleHandler) ListSalesDocs(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := h.pool.Query(c.Context(), `
		SELECT d.id, d.doc_no, d.doc_type::text, d.status::text,
		       d.customer_id, COALESCE(c.name, ''),
		       d.warehouse_id, COALESCE(w.name, ''),
		       d.total, COALESCE(d.note, ''), d.created_at,
		       (SELECT COUNT(*) FROM sales_document_items i WHERE i.doc_id = d.id)
		FROM sales_documents d
		LEFT JOIN customers c ON c.id = d.customer_id
		LEFT JOIN warehouses w ON w.id = d.warehouse_id
		ORDER BY d.id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	defer rows.Close()

	type doc struct {
		ID            int64           `json:"id"`
		DocNo         string          `json:"doc_no"`
		DocType       string          `json:"doc_type"`
		Status        string          `json:"status"`
		CustomerID    int64           `json:"customer_id"`
		CustomerName  string          `json:"customer_name"`
		WarehouseID   int64           `json:"warehouse_id"`
		WarehouseName string          `json:"warehouse_name"`
		Total         decimal.Decimal `json:"total"`
		Note          string          `json:"note"`
		CreatedAt     time.Time       `json:"created_at"`
		ItemCount     int             `json:"item_count"`
	}
	items := []doc{}
	for rows.Next() {
		var d doc
		if err := rows.Scan(&d.ID, &d.DocNo, &d.DocType, &d.Status,
			&d.CustomerID, &d.CustomerName, &d.WarehouseID, &d.WarehouseName,
			&d.Total, &d.Note, &d.CreatedAt, &d.ItemCount); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		items = append(items, d)
	}
	return c.JSON(fiber.Map{"data": items})
}

// GetSalesDoc godoc
// @Summary      Get Sales Document
// @Description  Detail quotation / sales order beserta item
// @Tags         Wholesale
// @Produce      json
// @Param        id   path      int  true  "Document ID"
// @Success      200  {object}  map[string]interface{}
// @Failure      404  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/sales-documents/{id} [get]
func (h *WholesaleHandler) GetSalesDoc(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var doc struct {
		ID            int64           `json:"id"`
		DocNo         string          `json:"doc_no"`
		DocType       string          `json:"doc_type"`
		Status        string          `json:"status"`
		CustomerID    int64           `json:"customer_id"`
		CustomerName  string          `json:"customer_name"`
		WarehouseID   int64           `json:"warehouse_id"`
		WarehouseName string          `json:"warehouse_name"`
		Subtotal      decimal.Decimal `json:"subtotal"`
		Total         decimal.Decimal `json:"total"`
		Note          string          `json:"note"`
		CreatedAt     time.Time       `json:"created_at"`
		Items         []salesDocItem  `json:"items"`
	}
	err := h.pool.QueryRow(c.Context(), `
		SELECT d.id, d.doc_no, d.doc_type::text, d.status::text,
		       d.customer_id, COALESCE(c.name, ''),
		       d.warehouse_id, COALESCE(w.name, ''),
		       d.subtotal, d.total, COALESCE(d.note, ''), d.created_at
		FROM sales_documents d
		LEFT JOIN customers c ON c.id = d.customer_id
		LEFT JOIN warehouses w ON w.id = d.warehouse_id
		WHERE d.id = $1
	`, id).Scan(&doc.ID, &doc.DocNo, &doc.DocType, &doc.Status,
		&doc.CustomerID, &doc.CustomerName, &doc.WarehouseID, &doc.WarehouseName,
		&doc.Subtotal, &doc.Total, &doc.Note, &doc.CreatedAt)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "sales document not found"})
	}

	rows, err := h.pool.Query(c.Context(), `
		SELECT id, product_id, product_name, sku, qty, unit_price, discount, subtotal
		FROM sales_document_items
		WHERE doc_id = $1
		ORDER BY sort_order, id
	`, id)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	defer rows.Close()
	doc.Items = []salesDocItem{}
	for rows.Next() {
		var item salesDocItem
		if err := rows.Scan(&item.ID, &item.ProductID, &item.ProductName, &item.SKU,
			&item.Qty, &item.UnitPrice, &item.Discount, &item.Subtotal); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		doc.Items = append(doc.Items, item)
	}
	return c.JSON(fiber.Map{"data": doc})
}

type salesDocItem struct {
	ID          int64           `json:"id"`
	ProductID   int64           `json:"product_id"`
	ProductName string          `json:"product_name"`
	SKU         string          `json:"sku"`
	Qty         int             `json:"qty"`
	UnitPrice   decimal.Decimal `json:"unit_price"`
	Discount    decimal.Decimal `json:"discount"`
	Subtotal    decimal.Decimal `json:"subtotal"`
}

// ListFulfillment godoc
// @Summary      List Fulfillment Tasks
// @Description  Menampilkan daftar picking/fulfillment gudang
// @Tags         Wholesale
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Failure      500  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/fulfillment [get]
func (h *WholesaleHandler) ListFulfillment(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT f.id, f.task_no, f.transaction_id, COALESCE(t.invoice_no, ''),
		       f.warehouse_id, COALESCE(w.name, ''), f.status, f.created_at
		FROM fulfillment_tasks f
		LEFT JOIN transactions t ON t.id = f.transaction_id
		LEFT JOIN warehouses w ON w.id = f.warehouse_id
		ORDER BY f.id DESC
		LIMIT 50
	`)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	defer rows.Close()

	type task struct {
		ID            int64     `json:"id"`
		TaskNo        string    `json:"task_no"`
		TransactionID int64     `json:"transaction_id"`
		InvoiceNo     string    `json:"invoice_no"`
		WarehouseID   int64     `json:"warehouse_id"`
		WarehouseName string    `json:"warehouse_name"`
		Status        string    `json:"status"`
		CreatedAt     time.Time `json:"created_at"`
	}
	items := []task{}
	for rows.Next() {
		var t task
		if err := rows.Scan(&t.ID, &t.TaskNo, &t.TransactionID, &t.InvoiceNo,
			&t.WarehouseID, &t.WarehouseName, &t.Status, &t.CreatedAt); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		items = append(items, t)
	}
	return c.JSON(fiber.Map{"data": items})
}

// ListAR godoc
// @Summary      List Accounts Receivable
// @Description  Menampilkan daftar piutang pelanggan (tempo)
// @Tags         Wholesale
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Failure      500  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/ar [get]
func (h *WholesaleHandler) ListAR(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT t.id, COALESCE(t.customer_id, 0), COALESCE(c.name, ''),
		       t.invoice_no, t.total, COALESCE(t.paid_amount, 0),
		       t.payment_status::text, t.created_at
		FROM transactions t
		LEFT JOIN customers c ON c.id = t.customer_id
		WHERE t.payment_type = 'tempo' AND t.status <> 'cancelled'
		ORDER BY t.id DESC
		LIMIT 100
	`)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	defer rows.Close()

	type ar struct {
		ID           int64           `json:"id"`
		CustomerID   int64           `json:"customer_id"`
		CustomerName string          `json:"customer_name"`
		InvoiceNo    string          `json:"invoice_no"`
		Amount       decimal.Decimal `json:"amount"`
		PaidAmount   decimal.Decimal `json:"paid_amount"`
		Status       string          `json:"status"`
		CreatedAt    time.Time       `json:"created_at"`
	}
	items := []ar{}
	for rows.Next() {
		var a ar
		if err := rows.Scan(&a.ID, &a.CustomerID, &a.CustomerName, &a.InvoiceNo,
			&a.Amount, &a.PaidAmount, &a.Status, &a.CreatedAt); err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		items = append(items, a)
	}
	return c.JSON(fiber.Map{"data": items})
}
