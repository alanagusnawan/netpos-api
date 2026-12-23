package handler

import (
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type MasterCatalogHandler struct {
	pool *pgxpool.Pool
}

func NewMasterCatalogHandler(pool *pgxpool.Pool) *MasterCatalogHandler {
	return &MasterCatalogHandler{pool: pool}
}

// ListCategories godoc
// @Summary      List Categories
// @Tags         Master Catalog
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/categories [get]
func (h *MasterCatalogHandler) ListCategories(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, name, COALESCE(parent_id, 0), is_active FROM categories WHERE is_active = TRUE ORDER BY id DESC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		ParentID int64  `json:"parent_id"`
		IsActive bool   `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Name, &it.ParentID, &it.IsActive) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// CreateCategory godoc
// @Summary      Create Category
// @Tags         Master Catalog
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Category"
// @Success      201   {object}  model.IDResponse
// @Security     BearerAuth
// @Router       /api/categories [post]
func (h *MasterCatalogHandler) CreateCategory(c *fiber.Ctx) error {
	var body struct {
		Name     string `json:"name"`
		ParentID *int64 `json:"parent_id"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}
	var id int64
	err := h.pool.QueryRow(c.Context(), `INSERT INTO categories (name, parent_id) VALUES ($1, $2) RETURNING id`, body.Name, body.ParentID).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

// UpdateCategory godoc
// @Summary      Update Category
// @Tags         Master Catalog
// @Accept       json
// @Produce      json
// @Param        id    path      int                     true  "ID"
// @Param        body  body      map[string]interface{}  true  "Category"
// @Success      200   {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/categories/{id} [put]
func (h *MasterCatalogHandler) UpdateCategory(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var body struct {
		Name     string `json:"name"`
		IsActive *bool  `json:"is_active"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	_, err = h.pool.Exec(c.Context(), `UPDATE categories SET name = COALESCE(NULLIF($1,''), name), is_active = COALESCE($2, is_active) WHERE id = $3`, body.Name, body.IsActive, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

// DeleteCategory godoc
// @Summary      Delete Category
// @Tags         Master Catalog
// @Produce      json
// @Param        id   path      int  true  "ID"
// @Success      200  {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/categories/{id} [delete]
func (h *MasterCatalogHandler) DeleteCategory(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	_, err = h.pool.Exec(c.Context(), `UPDATE categories SET is_active = FALSE, updated_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

// ListBrands godoc
// @Summary      List Brands
// @Tags         Master Catalog
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/brands [get]
func (h *MasterCatalogHandler) ListBrands(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, name, is_active FROM brands ORDER BY id DESC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		IsActive bool   `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Name, &it.IsActive) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// CreateBrand godoc
// @Summary      Create Brand
// @Tags         Master Catalog
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Brand"
// @Success      201   {object}  model.IDResponse
// @Security     BearerAuth
// @Router       /api/brands [post]
func (h *MasterCatalogHandler) CreateBrand(c *fiber.Ctx) error {
	var body struct {
		Name string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}
	var id int64
	err := h.pool.QueryRow(c.Context(), `INSERT INTO brands (name) VALUES ($1) RETURNING id`, body.Name).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

// UpdateBrand godoc
// @Summary      Update Brand
// @Tags         Master Catalog
// @Accept       json
// @Produce      json
// @Param        id    path      int                     true  "ID"
// @Param        body  body      map[string]interface{}  true  "Brand"
// @Success      200   {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/brands/{id} [put]
func (h *MasterCatalogHandler) UpdateBrand(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var body struct {
		Name     string `json:"name"`
		IsActive *bool  `json:"is_active"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	_, err = h.pool.Exec(c.Context(), `UPDATE brands SET name = COALESCE(NULLIF($1,''), name), is_active = COALESCE($2, is_active) WHERE id = $3`, body.Name, body.IsActive, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

// DeleteBrand godoc
// @Summary      Delete Brand
// @Tags         Master Catalog
// @Produce      json
// @Param        id   path      int  true  "ID"
// @Success      200  {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/brands/{id} [delete]
func (h *MasterCatalogHandler) DeleteBrand(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	_, err = h.pool.Exec(c.Context(), `UPDATE brands SET is_active = FALSE WHERE id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

// ListUnits godoc
// @Summary      List Units
// @Tags         Master Catalog
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/units [get]
func (h *MasterCatalogHandler) ListUnits(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, code, name FROM units ORDER BY id ASC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID   int64  `json:"id"`
		Code string `json:"code"`
		Name string `json:"name"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Code, &it.Name) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// CreateUnit godoc
// @Summary      Create Unit
// @Tags         Master Catalog
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Unit"
// @Success      201   {object}  model.IDResponse
// @Security     BearerAuth
// @Router       /api/units [post]
func (h *MasterCatalogHandler) CreateUnit(c *fiber.Ctx) error {
	var body struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}
	if body.Code == "" {
		body.Code = body.Name
	}
	var id int64
	err := h.pool.QueryRow(c.Context(), `INSERT INTO units (code, name) VALUES ($1, $2) RETURNING id`, body.Code, body.Name).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

// UpdateUnit godoc
// @Summary      Update Unit
// @Tags         Master Catalog
// @Accept       json
// @Produce      json
// @Param        id    path      int                     true  "ID"
// @Param        body  body      map[string]interface{}  true  "Unit"
// @Success      200   {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/units/{id} [put]
func (h *MasterCatalogHandler) UpdateUnit(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var body struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	_, err = h.pool.Exec(c.Context(), `UPDATE units SET code = COALESCE(NULLIF($1,''), code), name = COALESCE(NULLIF($2,''), name) WHERE id = $3`, body.Code, body.Name, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

// DeleteUnit godoc
// @Summary      Delete Unit
// @Tags         Master Catalog
// @Produce      json
// @Param        id   path      int  true  "ID"
// @Success      200  {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/units/{id} [delete]
func (h *MasterCatalogHandler) DeleteUnit(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var used int
	if err := h.pool.QueryRow(c.Context(), `SELECT COUNT(*) FROM products WHERE unit_id = $1 AND deleted_at IS NULL`, id).Scan(&used); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if used > 0 {
		return c.Status(409).JSON(fiber.Map{"error": "satuan masih dipakai produk"})
	}
	_, err = h.pool.Exec(c.Context(), `DELETE FROM units WHERE id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

// ListAttributes godoc
// @Summary      List Product Attributes
// @Tags         Master Catalog
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/attributes [get]
func (h *MasterCatalogHandler) ListAttributes(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, name FROM product_attributes ORDER BY id DESC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Name) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// CreateAttribute godoc
// @Summary      Create Product Attribute
// @Tags         Master Catalog
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Attribute"
// @Success      201   {object}  model.IDResponse
// @Security     BearerAuth
// @Router       /api/attributes [post]
func (h *MasterCatalogHandler) CreateAttribute(c *fiber.Ctx) error {
	var body struct {
		Name string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}
	var id int64
	err := h.pool.QueryRow(c.Context(), `INSERT INTO product_attributes (name) VALUES ($1) RETURNING id`, body.Name).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

// ListVariants godoc
// @Summary      List Product Variants
// @Tags         Master Catalog
// @Produce      json
// @Param        id   path      int  true  "Product ID"
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/products/{id}/variants [get]
func (h *MasterCatalogHandler) ListVariants(c *fiber.Ctx) error {
	pid, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	rows, err := h.pool.Query(c.Context(), `SELECT id, sku, name, COALESCE(price_adjustment, 0), stock FROM product_variants WHERE product_id = $1 AND is_active = TRUE`, pid)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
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

// ListBundles godoc
// @Summary      List Product Bundles
// @Tags         Master Catalog
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/bundles [get]
func (h *MasterCatalogHandler) ListBundles(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT pb.id, COALESCE(p.name, ''), pb.bundle_price, pb.is_active
		FROM product_bundles pb
		LEFT JOIN products p ON p.id = pb.bundle_product_id
		ORDER BY pb.id DESC
	`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID       int64           `json:"id"`
		Name     string          `json:"name"`
		Price    decimal.Decimal `json:"bundle_price"`
		IsActive bool            `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Name, &it.Price, &it.IsActive) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListPriceLists godoc
// @Summary      List Price Lists
// @Tags         Master Catalog
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/price-lists [get]
func (h *MasterCatalogHandler) ListPriceLists(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, name, is_active FROM price_lists ORDER BY id DESC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		IsActive bool   `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Name, &it.IsActive) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// CreateVariant adds a variant to an existing product.
func (h *MasterCatalogHandler) CreateVariant(c *fiber.Ctx) error {
	productID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || productID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid product id"})
	}
	var body struct {
		SKU             string  `json:"sku"`
		Name            string  `json:"name"`
		PriceAdjustment float64 `json:"price_adjustment"`
		Stock           int     `json:"stock"`
		Barcode         string  `json:"barcode"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name is required"})
	}
	if body.Stock < 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "stock must be >= 0"})
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO product_variants (product_id, sku, name, price_adjustment, stock, barcode, is_active)
		VALUES ($1, NULLIF($2, ''), $3, $4, $5, NULLIF($6, ''), TRUE)
		RETURNING id
	`, productID, strings.TrimSpace(body.SKU), strings.TrimSpace(body.Name), body.PriceAdjustment, body.Stock, strings.TrimSpace(body.Barcode)).Scan(&id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// DeleteVariant deactivates a product variant.
func (h *MasterCatalogHandler) DeleteVariant(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid variant id"})
	}
	tag, err := h.pool.Exec(c.Context(), `UPDATE product_variants SET is_active = FALSE WHERE id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "variant not found"})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

// CreateBundle creates a product bundle with its component items.
func (h *MasterCatalogHandler) CreateBundle(c *fiber.Ctx) error {
	var body struct {
		BundleProductID int64   `json:"bundle_product_id"`
		BundlePrice     float64 `json:"bundle_price"`
		Items           []struct {
			ProductID int64 `json:"product_id"`
			Qty       int   `json:"qty"`
		} `json:"items"`
	}
	if err := c.BodyParser(&body); err != nil || body.BundleProductID <= 0 || len(body.Items) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "bundle_product_id dan minimal 1 item wajib diisi"})
	}
	if body.BundlePrice < 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "bundle_price must be >= 0"})
	}
	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var id int64
	if err := tx.QueryRow(c.Context(), `
		INSERT INTO product_bundles (bundle_product_id, bundle_price, is_active)
		VALUES ($1, $2, TRUE)
		RETURNING id
	`, body.BundleProductID, body.BundlePrice).Scan(&id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	for _, it := range body.Items {
		if it.ProductID <= 0 || it.Qty <= 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "setiap item bundle harus memiliki product_id > 0 dan qty > 0"})
		}
		if _, err := tx.Exec(c.Context(), `
			INSERT INTO product_bundle_items (bundle_id, component_product_id, qty)
			VALUES ($1, $2, $3)
		`, id, it.ProductID, it.Qty); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}
	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// DeleteBundle deactivates a product bundle.
func (h *MasterCatalogHandler) DeleteBundle(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid bundle id"})
	}
	tag, err := h.pool.Exec(c.Context(), `UPDATE product_bundles SET is_active = FALSE WHERE id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "bundle not found"})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

// CreatePriceList creates a customer tier price list.
func (h *MasterCatalogHandler) CreatePriceList(c *fiber.Ctx) error {
	var body struct {
		Name         string `json:"name"`
		CustomerTier string `json:"customer_tier"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name is required"})
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO price_lists (name, customer_tier, is_active)
		VALUES ($1, NULLIF($2, '')::customer_tier, TRUE)
		RETURNING id
	`, strings.TrimSpace(body.Name), strings.TrimSpace(body.CustomerTier)).Scan(&id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// DeletePriceList deactivates a price list.
func (h *MasterCatalogHandler) DeletePriceList(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid price list id"})
	}
	tag, err := h.pool.Exec(c.Context(), `UPDATE price_lists SET is_active = FALSE WHERE id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "price list not found"})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

// GetLabelQueue returns products filtered for price-label printing (unprinted, price_changed, or all).
func (h *MasterCatalogHandler) GetLabelQueue(c *fiber.Ctx) error {
	mode := strings.ToLower(strings.TrimSpace(c.Query("mode", "unprinted")))
	search := strings.TrimSpace(c.Query("search", ""))
	limit, offset := parsePagination(c, 100, 300)

	var unprintedCount, priceChangedCount int
	_ = h.pool.QueryRow(c.Context(), `
		SELECT
			COUNT(*) FILTER (WHERE label_printed_at IS NULL),
			COUNT(*) FILTER (WHERE price_changed_at IS NOT NULL AND (label_printed_at IS NULL OR price_changed_at > label_printed_at))
		FROM products
		WHERE deleted_at IS NULL AND is_active = TRUE
	`).Scan(&unprintedCount, &priceChangedCount)

	rows, err := h.pool.Query(c.Context(), `
		SELECT p.id, COALESCE(p.sku, ''), p.name, p.price,
		       COALESCE(p.wholesale_price, 0), COALESCE(p.min_wholesale_qty, 1),
		       COALESCE(p.member_price, 0),
		       p.label_printed_at, p.price_changed_at
		FROM products p
		WHERE p.deleted_at IS NULL
		  AND p.is_active = TRUE
		  AND ($1 = '' OR p.name ILIKE '%' || $1 || '%' OR p.sku ILIKE '%' || $1 || '%')
		  AND (
			$2 = 'all'
			OR ($2 = 'unprinted' AND p.label_printed_at IS NULL)
			OR ($2 = 'price_changed' AND p.price_changed_at IS NOT NULL AND (p.label_printed_at IS NULL OR p.price_changed_at > p.label_printed_at))
		  )
		ORDER BY
			CASE WHEN p.price_changed_at IS NOT NULL AND (p.label_printed_at IS NULL OR p.price_changed_at > p.label_printed_at) THEN 0 ELSE 1 END,
			p.id DESC
		LIMIT $3 OFFSET $4
	`, search, mode, limit, offset)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type item struct {
		ID              int64           `json:"id"`
		SKU             string          `json:"sku"`
		Name            string          `json:"name"`
		Price           decimal.Decimal `json:"price"`
		WholesalePrice  decimal.Decimal `json:"wholesale_price"`
		MinWholesaleQty int             `json:"min_wholesale_qty"`
		MemberPrice     decimal.Decimal `json:"member_price"`
		LabelPrintedAt  *time.Time      `json:"label_printed_at,omitempty"`
		PriceChangedAt  *time.Time      `json:"price_changed_at,omitempty"`
	}
	out := make([]item, 0)
	for rows.Next() {
		var it item
		if rows.Scan(
			&it.ID, &it.SKU, &it.Name, &it.Price,
			&it.WholesalePrice, &it.MinWholesaleQty, &it.MemberPrice,
			&it.LabelPrintedAt, &it.PriceChangedAt,
		) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{
		"data":                out,
		"unprinted_count":     unprintedCount,
		"price_changed_count": priceChangedCount,
	})
}

// MarkLabelsPrinted stamps label_printed_at = NOW() on the given product IDs.
func (h *MasterCatalogHandler) MarkLabelsPrinted(c *fiber.Ctx) error {
	var body struct {
		ProductIDs []int64 `json:"product_ids"`
	}
	if err := c.BodyParser(&body); err != nil || len(body.ProductIDs) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "product_ids wajib diisi"})
	}
	tag, err := h.pool.Exec(c.Context(), `
		UPDATE products
		SET label_printed_at = NOW()
		WHERE id = ANY($1) AND deleted_at IS NULL
	`, body.ProductIDs)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "ok", "updated": tag.RowsAffected()})
}
