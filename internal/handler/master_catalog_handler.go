package handler

import (
	"strconv"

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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Name     string `json:"name"`
		IsActive *bool  `json:"is_active"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	_, err := h.pool.Exec(c.Context(), `UPDATE categories SET name = COALESCE(NULLIF($1,''), name), is_active = COALESCE($2, is_active) WHERE id = $3`, body.Name, body.IsActive, id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	_, err := h.pool.Exec(c.Context(), `UPDATE categories SET is_active = FALSE, updated_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Name     string `json:"name"`
		IsActive *bool  `json:"is_active"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	_, err := h.pool.Exec(c.Context(), `UPDATE brands SET name = COALESCE(NULLIF($1,''), name), is_active = COALESCE($2, is_active) WHERE id = $3`, body.Name, body.IsActive, id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	_, err := h.pool.Exec(c.Context(), `UPDATE brands SET is_active = FALSE WHERE id = $1`, id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	_, err := h.pool.Exec(c.Context(), `UPDATE units SET code = COALESCE(NULLIF($1,''), code), name = COALESCE(NULLIF($2,''), name) WHERE id = $3`, body.Code, body.Name, id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var used int
	if err := h.pool.QueryRow(c.Context(), `SELECT COUNT(*) FROM products WHERE unit_id = $1 AND deleted_at IS NULL`, id).Scan(&used); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	if used > 0 {
		return c.Status(409).JSON(fiber.Map{"error": "satuan masih dipakai produk"})
	}
	_, err := h.pool.Exec(c.Context(), `DELETE FROM units WHERE id = $1`, id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	rows, err := h.pool.Query(c.Context(), `SELECT id, sku, name, price, stock FROM product_variants WHERE product_id = $1 AND deleted_at IS NULL`, pid)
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

// ListBundles godoc
// @Summary      List Product Bundles
// @Tags         Master Catalog
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/bundles [get]
func (h *MasterCatalogHandler) ListBundles(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, name, bundle_price, is_active FROM product_bundles ORDER BY id DESC`)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
