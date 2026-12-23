package handler

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type TransferHandler struct {
	pool *pgxpool.Pool
}

func NewTransferHandler(pool *pgxpool.Pool) *TransferHandler {
	return &TransferHandler{pool: pool}
}

// LowStock godoc
// @Summary      Low Stock Alerts
// @Description  Menampilkan produk dengan stok di bawah minimum
// @Tags         Inventory
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Failure      500  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/inventory/low-stock [get]
func (h *TransferHandler) LowStock(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT p.id, p.sku, p.name, p.stock, COALESCE(p.low_stock_threshold, 0)
		FROM products p
		WHERE p.deleted_at IS NULL AND p.track_stock = TRUE AND p.stock <= COALESCE(p.low_stock_threshold, 0)
		ORDER BY p.stock ASC
		LIMIT 50
	`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type lowItem struct {
		ID       int64  `json:"id"`
		SKU      string `json:"sku"`
		Name     string `json:"name"`
		Stock    int    `json:"stock"`
		MinStock int    `json:"min_stock"`
	}
	var items []lowItem
	for rows.Next() {
		var it lowItem
		if err := rows.Scan(&it.ID, &it.SKU, &it.Name, &it.Stock, &it.MinStock); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		items = append(items, it)
	}
	return c.JSON(fiber.Map{"data": items})
}

// ListTransfers godoc
// @Summary      List Stock Transfers
// @Description  Menampilkan daftar transfer stok antar gudang
// @Tags         Inventory
// @Produce      json
// @Param        limit   query     int  false  "Limit"
// @Param        offset  query     int  false  "Offset"
// @Success      200     {object}  map[string]interface{}
// @Failure      500     {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/transfers [get]
func (h *TransferHandler) ListTransfers(c *fiber.Ctx) error {
	limit, offset := parsePagination(c, 20, 100)
	rows, err := h.pool.Query(c.Context(), `
		SELECT t.id, t.transfer_no, t.from_warehouse_id, fw.name,
		       t.to_warehouse_id, tw.name, t.status::text,
		       COALESCE(t.note, ''), t.created_at
		FROM stock_transfers t
		JOIN warehouses fw ON fw.id = t.from_warehouse_id
		JOIN warehouses tw ON tw.id = t.to_warehouse_id
		ORDER BY t.id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	type trfItem struct {
		ProductID    int64  `json:"product_id"`
		ProductName  string `json:"product_name"`
		SKU          string `json:"sku"`
		QtyRequested int    `json:"qty_requested"`
		QtySent      int    `json:"qty_sent"`
		QtyReceived  int    `json:"qty_received"`
		QtyInTransit int    `json:"qty_in_transit"`
	}
	type trf struct {
		ID              int64     `json:"id"`
		TransferNo      string    `json:"transfer_no"`
		FromWarehouseID int64     `json:"from_warehouse_id"`
		FromName        string    `json:"from_warehouse_name"`
		ToWarehouseID   int64     `json:"to_warehouse_id"`
		ToName          string    `json:"to_warehouse_name"`
		Status          string    `json:"status"`
		Note            string    `json:"note"`
		CreatedAt       time.Time `json:"created_at"`
		Items           []trfItem `json:"items"`
	}
	items := []trf{}
	index := map[int64]int{}
	for rows.Next() {
		var t trf
		if err := rows.Scan(&t.ID, &t.TransferNo, &t.FromWarehouseID, &t.FromName,
			&t.ToWarehouseID, &t.ToName, &t.Status, &t.Note, &t.CreatedAt); err != nil {
			rows.Close()
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		t.Items = []trfItem{}
		index[t.ID] = len(items)
		items = append(items, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if len(items) > 0 {
		ids := make([]int64, 0, len(items))
		for _, t := range items {
			ids = append(ids, t.ID)
		}
		itemRows, err := h.pool.Query(c.Context(), `
			SELECT ti.transfer_id, ti.product_id, p.name, p.sku,
			       ti.qty_requested, ti.qty_sent, ti.qty_received, ti.qty_in_transit
			FROM stock_transfer_items ti
			JOIN products p ON p.id = ti.product_id
			WHERE ti.transfer_id = ANY($1)
			ORDER BY ti.id
		`, ids)
		if err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		for itemRows.Next() {
			var transferID int64
			var it trfItem
			if err := itemRows.Scan(&transferID, &it.ProductID, &it.ProductName, &it.SKU,
				&it.QtyRequested, &it.QtySent, &it.QtyReceived, &it.QtyInTransit); err != nil {
				itemRows.Close()
				return internalError(c, "terjadi kesalahan pada server", err)
			}
			if i, ok := index[transferID]; ok {
				items[i].Items = append(items[i].Items, it)
			}
		}
		itemRows.Close()
	}
	return c.JSON(fiber.Map{"data": items})
}

// CreateTransfer godoc
// @Summary      Create Stock Transfer
// @Description  Membuat dokumen transfer stok antar gudang beserta item barang
// @Tags         Inventory
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Data transfer & items"
// @Success      201   {object}  model.IDResponse
// @Failure      400   {object}  model.ErrorResponse
// @Failure      500   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/transfers [post]
func (h *TransferHandler) CreateTransfer(c *fiber.Ctx) error {
	var body struct {
		FromWarehouseID int64  `json:"from_warehouse_id"`
		ToWarehouseID   int64  `json:"to_warehouse_id"`
		Note            string `json:"note"`
		Items           []struct {
			ProductID int64 `json:"product_id"`
			Qty       int   `json:"qty"`
		} `json:"items"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	if body.FromWarehouseID <= 0 || body.ToWarehouseID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "gudang asal dan tujuan wajib dipilih"})
	}
	if body.FromWarehouseID == body.ToWarehouseID {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "gudang asal dan tujuan tidak boleh sama"})
	}
	hasValidItem := false
	for _, it := range body.Items {
		if it.ProductID > 0 && it.Qty > 0 {
			hasValidItem = true
			break
		}
	}
	if !hasValidItem {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "minimal 1 item produk dengan qty > 0 wajib diisi"})
	}
	userID, _ := c.Locals("user_id").(int64)
	var trfNo string
	_ = h.pool.QueryRow(c.Context(), `SELECT next_sequence('transfer')`).Scan(&trfNo)

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var id int64
	err = tx.QueryRow(c.Context(), `
		INSERT INTO stock_transfers (transfer_no, from_warehouse_id, to_warehouse_id, note, created_by)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, trfNo, body.FromWarehouseID, body.ToWarehouseID, body.Note, userID).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	for _, it := range body.Items {
		if it.ProductID > 0 && it.Qty > 0 {
			if _, err := tx.Exec(c.Context(), `
				INSERT INTO stock_transfer_items (transfer_id, product_id, qty_requested)
				VALUES ($1, $2, $3)
			`, id, it.ProductID, it.Qty); err != nil {
				return internalError(c, "terjadi kesalahan pada server", err)
			}
		}
	}
	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// SendTransfer godoc
// @Summary      Send Stock Transfer
// @Tags         Inventory
// @Produce      json
// @Param        id   path      int  true  "Transfer ID"
// @Success      200  {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/transfers/{id}/send [post]
func (h *TransferHandler) SendTransfer(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	userID, _ := c.Locals("user_id").(int64)

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var status string
	var fromWarehouseID int64
	err = tx.QueryRow(c.Context(), `
		SELECT status::text, from_warehouse_id FROM stock_transfers WHERE id = $1 FOR UPDATE
	`, id).Scan(&status, &fromWarehouseID)
	if err != nil {
		return c.Status(404).JSON(fiber.Map{"error": "transfer tidak ditemukan"})
	}
	if status != "draft" {
		return c.Status(409).JSON(fiber.Map{"error": "transfer sudah diproses"})
	}

	type item struct {
		ProductID int64
		Qty       int
	}
	var items []item
	rows, err := tx.Query(c.Context(), `
		SELECT product_id, qty_requested FROM stock_transfer_items WHERE transfer_id = $1
	`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ProductID, &it.Qty); err != nil {
			rows.Close()
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		items = append(items, it)
	}
	rows.Close()

	for _, it := range items {
		tag, err := tx.Exec(c.Context(), `
			UPDATE inventory SET stock = stock - $1, updated_at = NOW()
			WHERE product_id = $2 AND warehouse_id = $3 AND variant_id IS NULL AND stock >= $1
		`, it.Qty, it.ProductID, fromWarehouseID)
		if err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		if tag.RowsAffected() == 0 {
			return c.Status(409).JSON(fiber.Map{"error": "stok gudang asal tidak mencukupi"})
		}
		if _, err := tx.Exec(c.Context(), `
			UPDATE stock_transfer_items SET qty_sent = $1, qty_in_transit = $1
			WHERE transfer_id = $2 AND product_id = $3
		`, it.Qty, id, it.ProductID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	if _, err := tx.Exec(c.Context(), `
		UPDATE stock_transfers
		SET status = 'in_transit', sent_at = NOW(), sent_by = $2
		WHERE id = $1
	`, id, userID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "in_transit"})
}

// ReceiveTransfer godoc
// @Summary      Receive Stock Transfer
// @Tags         Inventory
// @Produce      json
// @Param        id   path      int  true  "Transfer ID"
// @Success      200  {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/transfers/{id}/receive [post]
func (h *TransferHandler) ReceiveTransfer(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	userID, _ := c.Locals("user_id").(int64)

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var status string
	var toWarehouseID int64
	err = tx.QueryRow(c.Context(), `
		SELECT status::text, to_warehouse_id FROM stock_transfers WHERE id = $1 FOR UPDATE
	`, id).Scan(&status, &toWarehouseID)
	if err != nil {
		return c.Status(404).JSON(fiber.Map{"error": "transfer tidak ditemukan"})
	}
	if status != "in_transit" {
		return c.Status(409).JSON(fiber.Map{"error": "transfer belum dikirim"})
	}

	type item struct {
		ProductID int64
		Qty       int
	}
	var items []item
	rows, err := tx.Query(c.Context(), `
		SELECT product_id, qty_in_transit FROM stock_transfer_items WHERE transfer_id = $1
	`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	for rows.Next() {
		var it item
		if err := rows.Scan(&it.ProductID, &it.Qty); err != nil {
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
		tag, err := tx.Exec(c.Context(), `
			UPDATE inventory SET stock = stock + $1, updated_at = NOW()
			WHERE product_id = $2 AND warehouse_id = $3 AND variant_id IS NULL
		`, it.Qty, it.ProductID, toWarehouseID)
		if err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		if tag.RowsAffected() == 0 {
			if _, err := tx.Exec(c.Context(), `
				INSERT INTO inventory (product_id, warehouse_id, stock)
				VALUES ($1, $2, $3)
			`, it.ProductID, toWarehouseID, it.Qty); err != nil {
				return internalError(c, "terjadi kesalahan pada server", err)
			}
		}
		if _, err := tx.Exec(c.Context(), `
			UPDATE stock_transfer_items SET qty_received = $1, qty_in_transit = 0
			WHERE transfer_id = $2 AND product_id = $3
		`, it.Qty, id, it.ProductID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	if _, err := tx.Exec(c.Context(), `
		UPDATE stock_transfers
		SET status = 'received', received_at = NOW(), received_by = $2
		WHERE id = $1
	`, id, userID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "received"})
}
