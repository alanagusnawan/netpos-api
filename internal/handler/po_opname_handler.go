package handler

import (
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
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := h.pool.Query(c.Context(), `
		SELECT o.id, o.opname_no, o.warehouse_id, w.name, o.status::text,
		       COALESCE(o.note, ''), o.started_at
		FROM stock_opnames o
		JOIN warehouses w ON w.id = o.warehouse_id
		ORDER BY o.id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		o.Items = []opItem{}
		index[o.ID] = len(items)
		items = append(items, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		for itemRows.Next() {
			var opnameID int64
			var it opItem
			if err := itemRows.Scan(&opnameID, &it.ProductID, &it.ProductName, &it.SKU,
				&it.SystemQty, &it.CountedQty, &it.Difference); err != nil {
				itemRows.Close()
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer tx.Rollback(c.Context())

	var id int64
	err = tx.QueryRow(c.Context(), `
		INSERT INTO stock_opnames (opname_no, warehouse_id, note, created_by)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, opNo, body.WarehouseID, body.Note, userID).Scan(&id)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ProductID, &it.SystemQty, &it.CountedQty); err != nil {
			rows.Close()
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
				return c.Status(500).JSON(fiber.Map{"error": err.Error()})
			}
		} else {
			if _, err := tx.Exec(c.Context(), `
				UPDATE inventory SET stock = $1, updated_at = NOW()
				WHERE product_id = $2 AND warehouse_id = $3 AND variant_id IS NULL
			`, it.CountedQty, it.ProductID, warehouseID); err != nil {
				return c.Status(500).JSON(fiber.Map{"error": err.Error()})
			}
		}

		if _, err := tx.Exec(c.Context(), `
			INSERT INTO stock_movements
				(product_id, warehouse_id, type, qty, stock_before, stock_after, reference_type, reference_id, note, created_by)
			VALUES ($1, $2, 'opname', $3, $4, $5, 'stock_opname', $6, 'Penyesuaian stock opname', $7)
		`, it.ProductID, warehouseID, diff, before, it.CountedQty, id, userID); err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
	}

	if _, err := tx.Exec(c.Context(), `
		UPDATE stock_opnames
		SET status = 'completed', completed_at = NOW(), approved_by = $2
		WHERE id = $1
	`, id, userID); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	if err := tx.Commit(c.Context()); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer tx.Rollback(c.Context())

	var id int64
	err = tx.QueryRow(c.Context(), `
		INSERT INTO purchase_orders (po_number, supplier_id, warehouse_id, subtotal, total, note, created_by)
		VALUES ($1, $2, $3, $4, $4, $5, $6)
		RETURNING id
	`, poNo, body.SupplierID, body.WarehouseID, total, body.Note, userID).Scan(&id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	for _, it := range body.Items {
		if _, err := tx.Exec(c.Context(), `
			INSERT INTO purchase_order_items (po_id, product_id, qty_ordered, unit_cost)
			VALUES ($1, $2, $3, $4)
		`, id, it.ProductID, it.Qty, it.UnitCost); err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
	}
	if err := tx.Commit(c.Context()); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ProductID, &it.Qty, &it.UnitCost); err != nil {
			rows.Close()
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
				return c.Status(500).JSON(fiber.Map{"error": err.Error()})
			}
			before = 0
			if _, err := tx.Exec(c.Context(), `
				INSERT INTO inventory (product_id, warehouse_id, stock, avg_cost)
				VALUES ($1, $2, $3, $4)
			`, it.ProductID, warehouseID, before+it.Qty, it.UnitCost); err != nil {
				return c.Status(500).JSON(fiber.Map{"error": err.Error()})
			}
		} else {
			if _, err := tx.Exec(c.Context(), `
				UPDATE inventory
				SET stock = stock + $1, avg_cost = $2, updated_at = NOW()
				WHERE product_id = $3 AND warehouse_id = $4 AND variant_id IS NULL
			`, it.Qty, it.UnitCost, it.ProductID, warehouseID); err != nil {
				return c.Status(500).JSON(fiber.Map{"error": err.Error()})
			}
		}

		if _, err := tx.Exec(c.Context(), `
			INSERT INTO stock_movements
				(product_id, warehouse_id, type, qty, stock_before, stock_after, unit_cost, reference_type, reference_id, created_by)
			VALUES ($1, $2, 'purchase_in', $3, $4, $5, $6, 'purchase_order', $7, $8)
		`, it.ProductID, warehouseID, it.Qty, before, before+it.Qty, it.UnitCost, id, userID); err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}

		if _, err := tx.Exec(c.Context(), `
			UPDATE purchase_order_items SET qty_received = qty_ordered WHERE po_id = $1 AND product_id = $2
		`, id, it.ProductID); err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}
	}

	if _, err := tx.Exec(c.Context(), `
		UPDATE purchase_orders SET status = 'received', updated_at = NOW() WHERE id = $1
	`, id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	if err := tx.Commit(c.Context()); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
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
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		p.Items = []poItem{}
		index[p.ID] = len(items)
		items = append(items, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		for itemRows.Next() {
			var poID int64
			var it poItem
			if err := itemRows.Scan(&poID, &it.ProductID, &it.ProductName, &it.SKU,
				&it.QtyOrdered, &it.QtyReceived, &it.UnitCost); err != nil {
				itemRows.Close()
				return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
			}
			if i, ok := index[poID]; ok {
				items[i].Items = append(items[i].Items, it)
			}
		}
		itemRows.Close()
	}
	return c.JSON(fiber.Map{"data": items})
}
