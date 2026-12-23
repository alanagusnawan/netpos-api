package handler

import (
	"fmt"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type POOpnameHandler struct {
	pool *pgxpool.Pool
}

func NewPOOpnameHandler(pool *pgxpool.Pool) *POOpnameHandler {
	return &POOpnameHandler{pool: pool}
}

// ListOpnames godoc
// @Summary      List Stock Opnames
// @Description  Menampilkan daftar stock opname
// @Tags         Inventory
// @Produce      json
// @Param        limit   query     int  false  "Limit"
// @Param        offset  query     int  false  "Offset"
// @Success      200     {object}  map[string]interface{}
// @Failure      500     {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/opnames [get]
func (h *POOpnameHandler) ListOpnames(c *fiber.Ctx) error {
	limit, offset := parsePagination(c, 20, 100)
	rows, err := h.pool.Query(c.Context(), `
		SELECT o.id, o.opname_no, o.warehouse_id, w.name, o.status::text,
		       COALESCE(o.note, ''), o.started_at
		FROM stock_opnames o
		JOIN warehouses w ON w.id = o.warehouse_id
		ORDER BY o.id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	type opItem struct {
		ProductID   int64  `json:"product_id"`
		ProductName string `json:"product_name"`
		SKU         string `json:"sku"`
		SystemQty   int    `json:"system_qty"`
		CountedQty  int    `json:"counted_qty"`
		Difference  int    `json:"difference"`
	}
	type op struct {
		ID          int64     `json:"id"`
		OpnameNo    string    `json:"opname_no"`
		WarehouseID int64     `json:"warehouse_id"`
		Warehouse   string    `json:"warehouse_name"`
		Status      string    `json:"status"`
		Note        string    `json:"note"`
		CreatedAt   time.Time `json:"created_at"`
		Items       []opItem  `json:"items"`
	}
	items := []op{}
	index := map[int64]int{}
	for rows.Next() {
		var o op
		if err := rows.Scan(&o.ID, &o.OpnameNo, &o.WarehouseID, &o.Warehouse,
			&o.Status, &o.Note, &o.CreatedAt); err != nil {
			rows.Close()
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		o.Items = []opItem{}
		index[o.ID] = len(items)
		items = append(items, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if len(items) > 0 {
		ids := make([]int64, 0, len(items))
		for _, o := range items {
			ids = append(ids, o.ID)
		}
		itemRows, err := h.pool.Query(c.Context(), `
			SELECT oi.opname_id, oi.product_id, p.name, p.sku,
			       oi.system_qty, oi.counted_qty, oi.difference
			FROM stock_opname_items oi
			JOIN products p ON p.id = oi.product_id
			WHERE oi.opname_id = ANY($1)
			ORDER BY oi.id
		`, ids)
		if err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		for itemRows.Next() {
			var opnameID int64
			var it opItem
			if err := itemRows.Scan(&opnameID, &it.ProductID, &it.ProductName, &it.SKU,
				&it.SystemQty, &it.CountedQty, &it.Difference); err != nil {
				itemRows.Close()
				return internalError(c, "terjadi kesalahan pada server", err)
			}
			if i, ok := index[opnameID]; ok {
				items[i].Items = append(items[i].Items, it)
			}
		}
		itemRows.Close()
	}
	return c.JSON(fiber.Map{"data": items})
}

// CreateOpname godoc
// @Summary      Create Stock Opname
// @Description  Membuat sesi stock opname baru beserta item hasil hitung
// @Tags         Inventory
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Data opname & items"
// @Success      201   {object}  model.IDResponse
// @Failure      400   {object}  model.ErrorResponse
// @Failure      500   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/opnames [post]
func (h *POOpnameHandler) CreateOpname(c *fiber.Ctx) error {
	var body struct {
		WarehouseID int64  `json:"warehouse_id"`
		Note        string `json:"note"`
		Items       []struct {
			ProductID int64 `json:"product_id"`
			ActualQty int   `json:"actual_qty"`
		} `json:"items"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if body.WarehouseID == 0 {
		body.WarehouseID = 1
	}
	userID, _ := c.Locals("user_id").(int64)
	var opNo string
	_ = h.pool.QueryRow(c.Context(), `SELECT next_sequence('opname')`).Scan(&opNo)

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var id int64
	err = tx.QueryRow(c.Context(), `
		INSERT INTO stock_opnames (opname_no, warehouse_id, note, created_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, opNo, body.WarehouseID, body.Note, userID).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	for _, it := range body.Items {
		if it.ProductID > 0 {
			var sysQty int
			_ = tx.QueryRow(c.Context(), `SELECT COALESCE(stock, 0) FROM inventory WHERE product_id = $1 AND warehouse_id = $2 LIMIT 1`, it.ProductID, body.WarehouseID).Scan(&sysQty)
			_, _ = tx.Exec(c.Context(), `
				INSERT INTO stock_opname_items (opname_id, product_id, system_qty, counted_qty)
				VALUES ($1, $2, $3, $4)
			`, id, it.ProductID, sysQty, it.ActualQty)
		}
	}
	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// SubmitOpname godoc
// @Summary      Submit Stock Opname
// @Tags         Inventory
// @Produce      json
// @Param        id   path      int  true  "Opname ID"
// @Success      200  {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/opnames/{id}/submit [post]
func (h *POOpnameHandler) SubmitOpname(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	userID, _ := c.Locals("user_id").(int64)

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var status string
	var warehouseID int64
	err = tx.QueryRow(c.Context(), `
		SELECT status::text, warehouse_id FROM stock_opnames WHERE id = $1 FOR UPDATE
	`, id).Scan(&status, &warehouseID)
	if err != nil {
		return c.Status(404).JSON(fiber.Map{"error": "opname tidak ditemukan"})
	}
	if status == "completed" {
		return c.Status(409).JSON(fiber.Map{"error": "opname sudah diselesaikan"})
	}

	type item struct {
		ProductID  int64
		SystemQty  int
		CountedQty int
	}
	var items []item
	rows, err := tx.Query(c.Context(), `
		SELECT product_id, system_qty, counted_qty
		FROM stock_opname_items WHERE opname_id = $1
	`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ProductID, &it.SystemQty, &it.CountedQty); err != nil {
			rows.Close()
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		items = append(items, it)
	}
	rows.Close()

	for _, it := range items {
		var before int
		err := tx.QueryRow(c.Context(), `
			SELECT stock FROM inventory
			WHERE product_id = $1 AND warehouse_id = $2 AND variant_id IS NULL
			FOR UPDATE
		`, it.ProductID, warehouseID).Scan(&before)
		if err != nil && err != pgx.ErrNoRows {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		if err == pgx.ErrNoRows {
			before = 0
		}
		diff := it.CountedQty - before
		if diff == 0 {
			continue
		}

		if before == 0 && err == pgx.ErrNoRows {
			if _, err := tx.Exec(c.Context(), `
				INSERT INTO inventory (product_id, warehouse_id, stock)
				VALUES ($1, $2, $3)
			`, it.ProductID, warehouseID, it.CountedQty); err != nil {
				return internalError(c, "terjadi kesalahan pada server", err)
			}
		} else {
			if _, err := tx.Exec(c.Context(), `
				UPDATE inventory SET stock = $1, updated_at = NOW()
				WHERE product_id = $2 AND warehouse_id = $3 AND variant_id IS NULL
			`, it.CountedQty, it.ProductID, warehouseID); err != nil {
				return internalError(c, "terjadi kesalahan pada server", err)
			}
		}

		if _, err := tx.Exec(c.Context(), `
			INSERT INTO stock_movements
				(product_id, warehouse_id, type, qty, stock_before, stock_after, reference_type, reference_id, note, created_by)
			VALUES ($1, $2, 'opname', $3, $4, $5, 'stock_opname', $6, 'Penyesuaian stock opname', $7)
		`, it.ProductID, warehouseID, diff, before, it.CountedQty, id, userID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	if _, err := tx.Exec(c.Context(), `
		UPDATE stock_opnames
		SET status = 'completed', completed_at = NOW(), approved_by = $2
		WHERE id = $1
	`, id, userID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "completed"})
}

// CreatePO godoc
// @Summary      Create Purchase Order
// @Tags         Purchasing
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Data PO & items"
// @Success      201   {object}  model.IDResponse
// @Security     BearerAuth
// @Router       /api/purchase-orders [post]
func (h *POOpnameHandler) CreatePO(c *fiber.Ctx) error {
	var body struct {
		SupplierID  int64  `json:"supplier_id"`
		WarehouseID int64  `json:"warehouse_id"`
		Note        string `json:"note"`
		Items       []struct {
			ProductID int64           `json:"product_id"`
			Qty       int             `json:"qty"`
			UnitCost  decimal.Decimal `json:"unit_cost"`
		} `json:"items"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	if body.SupplierID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "supplier_id wajib dipilih"})
	}
	if len(body.Items) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "minimal 1 item PO wajib diisi"})
	}
	for _, it := range body.Items {
		if it.ProductID <= 0 || it.Qty <= 0 || it.UnitCost.IsNegative() {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "setiap item harus memiliki product_id > 0, qty > 0, dan unit_cost >= 0"})
		}
	}
	if body.WarehouseID == 0 {
		body.WarehouseID = 1
	}
	userID, _ := c.Locals("user_id").(int64)
	var poNo string
	_ = h.pool.QueryRow(c.Context(), `SELECT next_sequence('po')`).Scan(&poNo)

	total := decimal.Zero
	for _, it := range body.Items {
		total = total.Add(it.UnitCost.Mul(decimal.NewFromInt(int64(it.Qty))))
	}

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var id int64
	err = tx.QueryRow(c.Context(), `
		INSERT INTO purchase_orders (po_number, supplier_id, warehouse_id, subtotal, total, note, created_by)
		VALUES ($1, $2, $3, $4, $4, $5, $6)
		RETURNING id
	`, poNo, body.SupplierID, body.WarehouseID, total, body.Note, userID).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	for _, it := range body.Items {
		if _, err := tx.Exec(c.Context(), `
			INSERT INTO purchase_order_items (po_id, product_id, qty_ordered, unit_cost)
			VALUES ($1, $2, $3, $4)
		`, id, it.ProductID, it.Qty, it.UnitCost); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}
	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

// ReceivePO godoc
// @Summary      Receive Purchase Order
// @Tags         Purchasing
// @Produce      json
// @Param        id   path      int  true  "PO ID"
// @Success      200  {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/purchase-orders/{id}/receive [post]
func (h *POOpnameHandler) ReceivePO(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	userID, _ := c.Locals("user_id").(int64)

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var status string
	var warehouseID int64
	err = tx.QueryRow(c.Context(), `
		SELECT status::text, COALESCE(warehouse_id, 1)
		FROM purchase_orders WHERE id = $1 FOR UPDATE
	`, id).Scan(&status, &warehouseID)
	if err != nil {
		return c.Status(404).JSON(fiber.Map{"error": "purchase order tidak ditemukan"})
	}
	if status == "received" || status == "cancelled" {
		return c.Status(409).JSON(fiber.Map{"error": "purchase order sudah selesai"})
	}

	type item struct {
		ProductID int64
		Qty       int
		UnitCost  decimal.Decimal
	}
	var items []item
	rows, err := tx.Query(c.Context(), `
		SELECT product_id, qty_ordered, unit_cost
		FROM purchase_order_items WHERE po_id = $1
	`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ProductID, &it.Qty, &it.UnitCost); err != nil {
			rows.Close()
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		items = append(items, it)
	}
	rows.Close()

	for _, it := range items {
		if it.Qty <= 0 {
			continue
		}
		var before int
		err := tx.QueryRow(c.Context(), `
			SELECT stock FROM inventory
			WHERE product_id = $1 AND warehouse_id = $2 AND variant_id IS NULL
			FOR UPDATE
		`, it.ProductID, warehouseID).Scan(&before)
		if err != nil {
			if err != pgx.ErrNoRows {
				return internalError(c, "terjadi kesalahan pada server", err)
			}
			before = 0
			if _, err := tx.Exec(c.Context(), `
				INSERT INTO inventory (product_id, warehouse_id, stock, avg_cost)
				VALUES ($1, $2, $3, $4)
			`, it.ProductID, warehouseID, before+it.Qty, it.UnitCost); err != nil {
				return internalError(c, "terjadi kesalahan pada server", err)
			}
		} else {
			if _, err := tx.Exec(c.Context(), `
				UPDATE inventory
				SET stock = stock + $1, avg_cost = $2, updated_at = NOW()
				WHERE product_id = $3 AND warehouse_id = $4 AND variant_id IS NULL
			`, it.Qty, it.UnitCost, it.ProductID, warehouseID); err != nil {
				return internalError(c, "terjadi kesalahan pada server", err)
			}
		}

		if _, err := tx.Exec(c.Context(), `
			INSERT INTO stock_movements
				(product_id, warehouse_id, type, qty, stock_before, stock_after, unit_cost, reference_type, reference_id, created_by)
			VALUES ($1, $2, 'purchase_in', $3, $4, $5, $6, 'purchase_order', $7, $8)
		`, it.ProductID, warehouseID, it.Qty, before, before+it.Qty, it.UnitCost, id, userID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}

		if _, err := tx.Exec(c.Context(), `
			UPDATE purchase_order_items SET qty_received = qty_ordered WHERE po_id = $1 AND product_id = $2
		`, id, it.ProductID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	if _, err := tx.Exec(c.Context(), `
		UPDATE purchase_orders SET status = 'received', updated_at = NOW() WHERE id = $1
	`, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "received"})
}

// ListPOs godoc
// @Summary      List Purchase Orders
// @Description  Menampilkan daftar purchase order ke supplier
// @Tags         Purchasing
// @Produce      json
// @Param        limit   query     int  false  "Limit"
// @Param        offset  query     int  false  "Offset"
// @Success      200     {object}  map[string]interface{}
// @Failure      500     {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/purchase-orders [get]
func (h *POOpnameHandler) ListPOs(c *fiber.Ctx) error {
	limit, offset := parsePagination(c, 20, 100)
	rows, err := h.pool.Query(c.Context(), `
		SELECT po.id, po.po_number, po.supplier_id, s.name,
		       COALESCE(po.warehouse_id, 0), COALESCE(w.name, ''),
		       po.total, po.status::text, COALESCE(po.note, ''), po.created_at
		FROM purchase_orders po
		JOIN suppliers s ON s.id = po.supplier_id
		LEFT JOIN warehouses w ON w.id = po.warehouse_id
		ORDER BY po.id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	type poItem struct {
		ProductID   int64           `json:"product_id"`
		ProductName string          `json:"product_name"`
		SKU         string          `json:"sku"`
		QtyOrdered  int             `json:"qty_ordered"`
		QtyReceived int             `json:"qty_received"`
		UnitCost    decimal.Decimal `json:"unit_cost"`
	}
	type po struct {
		ID           int64           `json:"id"`
		PONo         string          `json:"po_no"`
		SupplierID   int64           `json:"supplier_id"`
		SupplierName string          `json:"supplier_name"`
		WarehouseID  int64           `json:"warehouse_id"`
		Warehouse    string          `json:"warehouse_name"`
		Total        decimal.Decimal `json:"total"`
		Status       string          `json:"status"`
		Note         string          `json:"note"`
		CreatedAt    time.Time       `json:"created_at"`
		Items        []poItem        `json:"items"`
	}
	items := []po{}
	index := map[int64]int{}
	for rows.Next() {
		var p po
		if err := rows.Scan(&p.ID, &p.PONo, &p.SupplierID, &p.SupplierName,
			&p.WarehouseID, &p.Warehouse, &p.Total, &p.Status, &p.Note,
			&p.CreatedAt); err != nil {
			rows.Close()
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		p.Items = []poItem{}
		index[p.ID] = len(items)
		items = append(items, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if len(items) > 0 {
		ids := make([]int64, 0, len(items))
		for _, p := range items {
			ids = append(ids, p.ID)
		}
		itemRows, err := h.pool.Query(c.Context(), `
			SELECT poi.po_id, poi.product_id, p.name, p.sku,
			       poi.qty_ordered, poi.qty_received, poi.unit_cost
			FROM purchase_order_items poi
			JOIN products p ON p.id = poi.product_id
			WHERE poi.po_id = ANY($1)
			ORDER BY poi.id
		`, ids)
		if err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		for itemRows.Next() {
			var poID int64
			var it poItem
			if err := itemRows.Scan(&poID, &it.ProductID, &it.ProductName, &it.SKU,
				&it.QtyOrdered, &it.QtyReceived, &it.UnitCost); err != nil {
				itemRows.Close()
				return internalError(c, "terjadi kesalahan pada server", err)
			}
			if i, ok := index[poID]; ok {
				items[i].Items = append(items[i].Items, it)
			}
		}
		itemRows.Close()
	}
	return c.JSON(fiber.Map{"data": items})
}

// CancelPO cancels a draft or ordered purchase order.
func (h *POOpnameHandler) CancelPO(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid purchase order id"})
	}
	tag, err := h.pool.Exec(c.Context(), `
		UPDATE purchase_orders
		SET status = 'cancelled'
		WHERE id = $1 AND status IN ('draft', 'ordered')
	`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "PO tidak ditemukan atau sudah diterima/dibatalkan"})
	}
	return c.JSON(fiber.Map{"status": "cancelled"})
}

// ListRequisitions lists internal purchase requisitions.
func (h *POOpnameHandler) ListRequisitions(c *fiber.Ctx) error {
	limit, offset := parsePagination(c, 20, 100)
	rows, err := h.pool.Query(c.Context(), `
		SELECT r.id, r.req_no, r.warehouse_id, w.name, r.status, COALESCE(r.note, ''), r.created_at
		FROM purchase_requisitions r
		JOIN warehouses w ON w.id = r.warehouse_id
		ORDER BY r.id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type item struct {
		ID          int64     `json:"id"`
		ReqNo       string    `json:"req_no"`
		WarehouseID int64     `json:"warehouse_id"`
		Warehouse   string    `json:"warehouse_name"`
		Status      string    `json:"status"`
		Note        string    `json:"note"`
		CreatedAt   time.Time `json:"created_at"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.ReqNo, &it.WarehouseID, &it.Warehouse, &it.Status, &it.Note, &it.CreatedAt) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// CreateRequisition creates a new internal purchase requisition with items.
func (h *POOpnameHandler) CreateRequisition(c *fiber.Ctx) error {
	var body struct {
		WarehouseID int64  `json:"warehouse_id"`
		Note        string `json:"note"`
		Items       []struct {
			ProductID int64 `json:"product_id"`
			Qty       int   `json:"qty"`
		} `json:"items"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	if body.WarehouseID <= 0 {
		body.WarehouseID = 1
	}
	if len(body.Items) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "minimal 1 item wajib diisi"})
	}
	for _, it := range body.Items {
		if it.ProductID <= 0 || it.Qty <= 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "setiap item harus memiliki product_id > 0 dan qty > 0"})
		}
	}

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	userID, _ := c.Locals("user_id").(int64)
	reqNo := fmt.Sprintf("PR-%d-%d", body.WarehouseID, time.Now().UnixNano()%100000)

	var reqID int64
	if err := tx.QueryRow(c.Context(), `
		INSERT INTO purchase_requisitions (req_no, warehouse_id, requested_by, status, note)
		VALUES ($1, $2, NULLIF($3, 0), 'submitted', $4)
		RETURNING id
	`, reqNo, body.WarehouseID, userID, body.Note).Scan(&reqID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	for _, it := range body.Items {
		if _, err := tx.Exec(c.Context(), `
			INSERT INTO purchase_requisition_items (requisition_id, product_id, qty_requested)
			VALUES ($1, $2, $3)
		`, reqID, it.ProductID, it.Qty); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": reqID, "req_no": reqNo})
}

// ConvertRequisitionToPO converts a submitted/approved purchase requisition into a draft PO atomically.
func (h *POOpnameHandler) ConvertRequisitionToPO(c *fiber.Ctx) error {
	reqID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || reqID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid requisition id"})
	}
	var body struct {
		SupplierID int64  `json:"supplier_id"`
		Note       string `json:"note"`
	}
	if err := c.BodyParser(&body); err != nil || body.SupplierID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "supplier_id > 0 wajib diisi"})
	}

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var warehouseID int64
	var status string
	if err := tx.QueryRow(c.Context(), `
		SELECT warehouse_id, status FROM purchase_requisitions WHERE id = $1
	`, reqID).Scan(&warehouseID, &status); err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "requisition tidak ditemukan"})
	}
	if status != "submitted" && status != "approved" && status != "draft" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "requisition sudah dikonversi atau ditolak"})
	}

	userID, _ := c.Locals("user_id").(int64)
	poNo := fmt.Sprintf("PO-%d-%d", reqID, time.Now().UnixNano()%100000)

	var poID int64
	if err := tx.QueryRow(c.Context(), `
		INSERT INTO purchase_orders (po_number, supplier_id, warehouse_id, subtotal, total, status, note, created_by)
		VALUES ($1, $2, $3, 0, 0, 'draft', $4, NULLIF($5, 0))
		RETURNING id
	`, poNo, body.SupplierID, warehouseID, body.Note, userID).Scan(&poID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if _, err := tx.Exec(c.Context(), `
		INSERT INTO purchase_order_items (po_id, product_id, qty_ordered, unit_cost)
		SELECT $1, pri.product_id, pri.qty_requested, COALESCE(p.cost, 0)
		FROM purchase_requisition_items pri
		JOIN products p ON p.id = pri.product_id
		WHERE pri.requisition_id = $2
	`, poID, reqID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if _, err := tx.Exec(c.Context(), `
		UPDATE purchase_orders
		SET subtotal = COALESCE((SELECT SUM(subtotal) FROM purchase_order_items WHERE po_id = $1), 0),
		    total = COALESCE((SELECT SUM(subtotal) FROM purchase_order_items WHERE po_id = $1), 0)
		WHERE id = $1
	`, poID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if _, err := tx.Exec(c.Context(), `
		UPDATE purchase_requisitions
		SET status = 'converted', converted_po_id = $2, approved_by = NULLIF($3, 0), approved_at = NOW()
		WHERE id = $1
	`, reqID, poID, userID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"po_id": poID, "po_number": poNo})
}

// ReceivePOPartial receives specific item quantities for a purchase order and updates inventory atomically.
func (h *POOpnameHandler) ReceivePOPartial(c *fiber.Ctx) error {
	poID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || poID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid purchase order id"})
	}
	var body struct {
		Items []struct {
			ProductID int64 `json:"product_id"`
			Qty       int   `json:"qty"`
		} `json:"items"`
	}
	if err := c.BodyParser(&body); err != nil || len(body.Items) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "minimal 1 item wajib diisi"})
	}
	for _, it := range body.Items {
		if it.ProductID <= 0 || it.Qty <= 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "setiap item harus memiliki product_id > 0 dan qty > 0"})
		}
	}

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var warehouseID int64
	var status string
	if err := tx.QueryRow(c.Context(), `
		SELECT COALESCE(warehouse_id, 1), status::text FROM purchase_orders WHERE id = $1
	`, poID).Scan(&warehouseID, &status); err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "purchase order tidak ditemukan"})
	}
	if status == "cancelled" || status == "received" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "PO sudah selesai atau dibatalkan"})
	}

	userID, _ := c.Locals("user_id").(int64)
	for _, it := range body.Items {
		if _, err := tx.Exec(c.Context(), `
			UPDATE purchase_order_items
			SET qty_received = COALESCE(qty_received, 0) + $3
			WHERE po_id = $1 AND product_id = $2
		`, poID, it.ProductID, it.Qty); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		var stockAfter int
		if err := tx.QueryRow(c.Context(), `
			INSERT INTO inventory (product_id, warehouse_id, stock)
			VALUES ($1, $2, $3)
			ON CONFLICT (product_id, warehouse_id)
			DO UPDATE SET stock = inventory.stock + $3, updated_at = NOW()
			RETURNING stock
		`, it.ProductID, warehouseID, it.Qty).Scan(&stockAfter); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		if _, err := tx.Exec(c.Context(), `
			INSERT INTO stock_movements (product_id, warehouse_id, qty, stock_before, stock_after, type, reference_type, reference_id, note, created_by)
			VALUES ($1, $2, $3, $4, $5, 'purchase_in', 'purchase_order', $6, 'Partial PO receive', NULLIF($7, 0))
		`, it.ProductID, warehouseID, it.Qty, stockAfter-it.Qty, stockAfter, poID, userID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	var remaining int
	_ = tx.QueryRow(c.Context(), `
		SELECT COUNT(*) FROM purchase_order_items
		WHERE po_id = $1 AND COALESCE(qty_received, 0) < qty_ordered
	`, poID).Scan(&remaining)

	newStatus := "received"
	if remaining > 0 {
		newStatus = "partial_received"
	}
	if _, err := tx.Exec(c.Context(), `UPDATE purchase_orders SET status = $2 WHERE id = $1`, poID, newStatus); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": newStatus})
}

// CreatePOFromLowStock creates a draft purchase order pre-filled with low-stock items for a warehouse.
func (h *POOpnameHandler) CreatePOFromLowStock(c *fiber.Ctx) error {
	var body struct {
		SupplierID  int64  `json:"supplier_id"`
		WarehouseID int64  `json:"warehouse_id"`
		Note        string `json:"note"`
	}
	if err := c.BodyParser(&body); err != nil || body.SupplierID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "supplier_id > 0 wajib diisi"})
	}
	if body.WarehouseID <= 0 {
		body.WarehouseID = 1
	}

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	rows, err := tx.Query(c.Context(), `
		SELECT p.id, GREATEST(1, (p.low_stock_threshold * 2) - i.stock) AS order_qty, COALESCE(p.cost, 0)
		FROM inventory i
		JOIN products p ON p.id = i.product_id
		WHERE i.warehouse_id = $1
		  AND p.deleted_at IS NULL
		  AND p.is_active = TRUE
		  AND p.low_stock_threshold > 0
		  AND i.stock <= p.low_stock_threshold
		LIMIT 100
	`, body.WarehouseID)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	type lowItem struct {
		productID int64
		qty       int
		cost      decimal.Decimal
	}
	var items []lowItem
	for rows.Next() {
		var it lowItem
		if rows.Scan(&it.productID, &it.qty, &it.cost) == nil {
			items = append(items, it)
		}
	}
	rows.Close()

	if len(items) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "tidak ada produk low stock di gudang ini"})
	}

	userID, _ := c.Locals("user_id").(int64)
	poNo := fmt.Sprintf("PO-LS-%d-%d", body.WarehouseID, time.Now().UnixNano()%100000)

	var poID int64
	if err := tx.QueryRow(c.Context(), `
		INSERT INTO purchase_orders (po_number, supplier_id, warehouse_id, subtotal, total, status, note, created_by)
		VALUES ($1, $2, $3, 0, 0, 'draft', $4, NULLIF($5, 0))
		RETURNING id
	`, poNo, body.SupplierID, body.WarehouseID, body.Note, userID).Scan(&poID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	total := decimal.Zero
	for _, it := range items {
		sub := it.cost.Mul(decimal.NewFromInt(int64(it.qty)))
		total = total.Add(sub)
		if _, err := tx.Exec(c.Context(), `
			INSERT INTO purchase_order_items (po_id, product_id, qty_ordered, unit_cost)
			VALUES ($1, $2, $3, $4)
		`, poID, it.productID, it.qty, it.cost); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	if _, err := tx.Exec(c.Context(), `UPDATE purchase_orders SET subtotal = $2, total = $2 WHERE id = $1`, poID, total); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"po_id":     poID,
		"po_number": poNo,
		"items":     len(items),
		"total":     total,
	})
}

// CancelOpname cancels a draft or in-progress stock opname.
func (h *POOpnameHandler) CancelOpname(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid opname id"})
	}
	tag, err := h.pool.Exec(c.Context(), `
		UPDATE stock_opnames
		SET status = 'cancelled'
		WHERE id = $1 AND status IN ('draft', 'in_progress')
	`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "opname tidak ditemukan atau sudah disubmit/dibatalkan"})
	}
	return c.JSON(fiber.Map{"status": "cancelled"})
}
