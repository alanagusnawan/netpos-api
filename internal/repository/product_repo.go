package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/netpos/kasir-api/internal/model"
)

type ProductRepo struct {
	pool *pgxpool.Pool
}

func NewProductRepo(pool *pgxpool.Pool) *ProductRepo {
	return &ProductRepo{pool: pool}
}

func (r *ProductRepo) List(ctx context.Context, search string, limit, offset int) ([]model.Product, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT p.id, p.sku, p.name, p.short_name, p.category_id, p.brand_id, p.unit_id, p.price, p.cost, p.stock, p.is_active,
		       COALESCE(NULLIF(p.image_url, ''), (SELECT image_url FROM product_images pi WHERE pi.product_id = p.id AND pi.is_primary = TRUE LIMIT 1)) AS image_url
		FROM products p
		WHERE p.deleted_at IS NULL
		  AND ($1 = '' OR p.name ILIKE '%' || $1 || '%' OR p.sku ILIKE '%' || $1 || '%')
		ORDER BY p.name ASC
		LIMIT $2 OFFSET $3
	`, search, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []model.Product
	for rows.Next() {
		var p model.Product
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.ShortName, &p.CategoryID, &p.BrandID, &p.UnitID, &p.Price, &p.Cost, &p.Stock, &p.IsActive, &p.ImageURL); err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (r *ProductRepo) Count(ctx context.Context, search string) (int, error) {
	var total int
	err := r.pool.QueryRow(ctx, `
		SELECT COUNT(*)
		FROM products p
		WHERE p.deleted_at IS NULL
		  AND ($1 = '' OR p.name ILIKE '%' || $1 || '%' OR p.sku ILIKE '%' || $1 || '%')
	`, search).Scan(&total)
	return total, err
}

func (r *ProductRepo) GetByID(ctx context.Context, id int64) (*model.Product, error) {
	var p model.Product
	err := r.pool.QueryRow(ctx, `
		SELECT p.id, p.sku, p.name, p.short_name, p.category_id, p.brand_id, p.unit_id, p.price, p.cost, p.stock, p.is_active,
		       COALESCE(NULLIF(p.image_url, ''), (SELECT image_url FROM product_images pi WHERE pi.product_id = p.id AND pi.is_primary = TRUE LIMIT 1)) AS image_url
		FROM products p
		WHERE p.id = $1 AND p.deleted_at IS NULL
	`, id).Scan(&p.ID, &p.SKU, &p.Name, &p.ShortName, &p.CategoryID, &p.BrandID, &p.UnitID, &p.Price, &p.Cost, &p.Stock, &p.IsActive, &p.ImageURL)
	if err != nil {
		return nil, err
	}

	bRows, err := r.pool.Query(ctx, `SELECT barcode FROM product_barcodes WHERE product_id = $1`, id)
	if err == nil {
		defer bRows.Close()
		for bRows.Next() {
			var bc string
			if bRows.Scan(&bc) == nil {
				p.Barcodes = append(p.Barcodes, bc)
			}
		}
	}
	return &p, nil
}

func (r *ProductRepo) GetByBarcode(ctx context.Context, barcode string) (*model.Product, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		SELECT p.id
		FROM products p
		JOIN product_barcodes pb ON pb.product_id = p.id
		WHERE pb.barcode = $1 AND p.deleted_at IS NULL
		LIMIT 1
	`, barcode).Scan(&id)
	if err != nil {
		return nil, err
	}
	return r.GetByID(ctx, id)
}

func (r *ProductRepo) Create(ctx context.Context, req model.CreateProductRequest) (int64, error) {
	if req.UnitID == 0 {
		req.UnitID = 1
	}
	if req.WarehouseID == 0 {
		req.WarehouseID = 1
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO products (sku, name, short_name, category_id, brand_id, unit_id, price, cost, stock)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING id
	`, req.SKU, req.Name, req.ShortName, req.CategoryID, req.BrandID, req.UnitID, req.Price, req.Cost, req.InitialStock).Scan(&id)
	if err != nil {
		return 0, err
	}

	for _, bc := range req.Barcodes {
		if bc == "" {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO product_barcodes (product_id, barcode)
			VALUES ($1, $2)
			ON CONFLICT (barcode) DO NOTHING
		`, id, bc); err != nil {
			return 0, err
		}
	}

	if req.ImageURL != nil && *req.ImageURL != "" {
		if _, err := tx.Exec(ctx, `
			INSERT INTO product_images (product_id, image_url, is_primary)
			VALUES ($1, $2, TRUE)
		`, id, *req.ImageURL); err != nil {
			return 0, err
		}
	}

	if req.InitialStock > 0 {
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory (product_id, warehouse_id, stock)
			VALUES ($1, $2, $3)
		`, id, req.WarehouseID, req.InitialStock); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return id, nil
}

func (r *ProductRepo) Update(ctx context.Context, id int64, req model.CreateProductRequest) error {
	if req.UnitID == 0 {
		req.UnitID = 1
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE products
		SET sku = $1, name = $2, short_name = $3, category_id = $4, brand_id = $5, unit_id = $6, price = $7, cost = $8, updated_at = NOW()
		WHERE id = $9 AND deleted_at IS NULL
	`, req.SKU, req.Name, req.ShortName, req.CategoryID, req.BrandID, req.UnitID, req.Price, req.Cost, id); err != nil {
		return err
	}

	if len(req.Barcodes) > 0 {
		_, _ = tx.Exec(ctx, `DELETE FROM product_barcodes WHERE product_id = $1`, id)
		for _, bc := range req.Barcodes {
			if bc == "" {
				continue
			}
			_, _ = tx.Exec(ctx, `
				INSERT INTO product_barcodes (product_id, barcode)
				VALUES ($1, $2)
				ON CONFLICT (barcode) DO NOTHING
			`, id, bc)
		}
	}

	if req.ImageURL != nil && *req.ImageURL != "" {
		_, _ = tx.Exec(ctx, `UPDATE product_images SET is_primary = FALSE WHERE product_id = $1`, id)
		_, _ = tx.Exec(ctx, `
			INSERT INTO product_images (product_id, image_url, is_primary)
			VALUES ($1, $2, TRUE)
		`, id, *req.ImageURL)
	}

	return tx.Commit(ctx)
}

func (r *ProductRepo) Delete(ctx context.Context, id int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE products SET deleted_at = NOW() WHERE id = $1 AND deleted_at IS NULL`, id)
	return err
}

// BulkUpsert inserts or updates products by SKU inside a single transaction.
func (r *ProductRepo) BulkUpsert(ctx context.Context, items []model.Product) (int, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	count := 0
	for _, it := range items {
		unitID := it.UnitID
		if unitID <= 0 {
			unitID = 1
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO products (sku, name, unit_id, price, cost, stock, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (sku) DO UPDATE SET
				name = EXCLUDED.name,
				price = EXCLUDED.price,
				cost = EXCLUDED.cost,
				stock = EXCLUDED.stock,
				is_active = EXCLUDED.is_active,
				updated_at = NOW()
		`, it.SKU, it.Name, unitID, it.Price, it.Cost, it.Stock, it.IsActive); err != nil {
			return 0, err
		}
		count++
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return count, nil
}
