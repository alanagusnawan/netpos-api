package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/netpos/kasir-api/internal/model"
)

var ErrInsufficientStock = errors.New("stok tidak mencukupi")

type InventoryRepo struct {
	pool *pgxpool.Pool
}

func NewInventoryRepo(pool *pgxpool.Pool) *InventoryRepo {
	return &InventoryRepo{pool: pool}
}

func (r *InventoryRepo) ListWarehouses(ctx context.Context) ([]model.Warehouse, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, COALESCE(code, ''), name, is_default, is_active
		FROM warehouses
		WHERE is_active = TRUE
		ORDER BY id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []model.Warehouse
	for rows.Next() {
		var w model.Warehouse
		if err := rows.Scan(&w.ID, &w.Code, &w.Name, &w.IsDefault, &w.IsActive); err != nil {
			return nil, err
		}
		items = append(items, w)
	}
	return items, rows.Err()
}

func (r *InventoryRepo) ListAdjustmentReasons(ctx context.Context) ([]model.AdjustmentReason, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, code, name, direction
		FROM stock_adjustment_reasons
		WHERE is_active = TRUE
		ORDER BY id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []model.AdjustmentReason
	for rows.Next() {
		var it model.AdjustmentReason
		if err := rows.Scan(&it.ID, &it.Code, &it.Name, &it.Direction); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *InventoryRepo) ListInventory(ctx context.Context, warehouseID int64, limit, offset int) ([]model.InventoryItem, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if warehouseID > 0 {
		// Untuk gudang tertentu tampilkan semua produk ber-stok, termasuk yang
		// belum punya baris inventory (stok 0) agar bisa langsung disesuaikan.
		rows, err = r.pool.Query(ctx, `
			SELECT COALESCE(i.id, 0), p.id, p.name, p.sku, w.id, w.name,
			       COALESCE(i.stock, 0), COALESCE(i.reserved, 0)
			FROM products p
			JOIN warehouses w ON w.id = $1
			LEFT JOIN inventory i
			       ON i.product_id = p.id
			      AND i.warehouse_id = w.id
			      AND i.variant_id IS NULL
			WHERE p.deleted_at IS NULL
			  AND p.is_active = TRUE
			  AND p.track_stock = TRUE
			ORDER BY p.name ASC
			LIMIT $2 OFFSET $3
		`, warehouseID, limit, offset)
	} else {
		rows, err = r.pool.Query(ctx, `
			SELECT i.id, i.product_id, p.name, p.sku, i.warehouse_id, w.name, i.stock, i.reserved
			FROM inventory i
			JOIN products p ON p.id = i.product_id
			JOIN warehouses w ON w.id = i.warehouse_id
			WHERE p.deleted_at IS NULL
			ORDER BY i.id DESC
			LIMIT $1 OFFSET $2
		`, limit, offset)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []model.InventoryItem
	for rows.Next() {
		var it model.InventoryItem
		if err := rows.Scan(&it.ID, &it.ProductID, &it.ProductName, &it.SKU, &it.WarehouseID, &it.WarehouseName, &it.Quantity, &it.ReservedQty); err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (r *InventoryRepo) CountInventory(ctx context.Context, warehouseID int64) (int, error) {
	var total int
	var err error
	if warehouseID > 0 {
		err = r.pool.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM inventory i
			JOIN products p ON p.id = i.product_id
			WHERE i.warehouse_id = $1 AND p.deleted_at IS NULL
		`, warehouseID).Scan(&total)
	} else {
		err = r.pool.QueryRow(ctx, `
			SELECT COUNT(*)
			FROM inventory i
			JOIN products p ON p.id = i.product_id
			WHERE p.deleted_at IS NULL
		`).Scan(&total)
	}
	return total, err
}

func (r *InventoryRepo) AdjustStock(ctx context.Context, userID int64, req model.StockAdjustRequest) error {
	if req.ProductID <= 0 || req.WarehouseID <= 0 {
		return errors.New("product_id dan warehouse_id wajib diisi")
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var before int
	err = tx.QueryRow(ctx, `
		SELECT stock FROM inventory
		WHERE product_id = $1 AND warehouse_id = $2 AND variant_id IS NULL
		FOR UPDATE
	`, req.ProductID, req.WarehouseID).Scan(&before)
	exists := true
	if errors.Is(err, pgx.ErrNoRows) {
		exists = false
		before = 0
	} else if err != nil {
		return err
	}

	after := before + req.QtyChange
	if after < 0 {
		return ErrInsufficientStock
	}

	if exists {
		if _, err := tx.Exec(ctx, `
			UPDATE inventory SET stock = $1, updated_at = NOW()
			WHERE product_id = $2 AND warehouse_id = $3 AND variant_id IS NULL
		`, after, req.ProductID, req.WarehouseID); err != nil {
			return err
		}
	} else {
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory (product_id, warehouse_id, stock)
			VALUES ($1, $2, $3)
		`, req.ProductID, req.WarehouseID, after); err != nil {
			return err
		}
	}

	var reasonID *int64
	if req.ReasonCode != "" {
		var rid int64
		if err := tx.QueryRow(ctx, `
			SELECT id FROM stock_adjustment_reasons WHERE code = $1
		`, req.ReasonCode).Scan(&rid); err == nil {
			reasonID = &rid
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO stock_movements
			(product_id, warehouse_id, type, qty, stock_before, stock_after, reference_type, reason_id, note, created_by)
		VALUES ($1, $2, 'adjustment', $3, $4, $5, 'manual_adjustment', $6, $7, $8)
	`, req.ProductID, req.WarehouseID, req.QtyChange, before, after, reasonID, req.Note, userID); err != nil {
		return err
	}

	return tx.Commit(ctx)
}
