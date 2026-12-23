package handler

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/netpos/kasir-api/internal/model"
	"github.com/netpos/kasir-api/internal/repository"
	"github.com/shopspring/decimal"
)

type ProductHandler struct {
	repo *repository.ProductRepo
}

func NewProductHandler(repo *repository.ProductRepo) *ProductHandler {
	return &ProductHandler{repo: repo}
}

// List godoc
// @Summary      List Products
// @Description  Menampilkan daftar produk dengan pencarian dan pagination
// @Tags         Products
// @Produce      json
// @Param        q       query     string  false  "Kata kunci pencarian (nama atau SKU)"
// @Param        limit   query     int     false  "Jumlah data per halaman (default 20, max 100)"
// @Param        offset  query     int     false  "Offset data (default 0)"
// @Success      200     {object}  model.ProductListResponse
// @Failure      401     {object}  model.ErrorResponse
// @Failure      403     {object}  model.ErrorResponse
// @Failure      500     {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/products [get]
func (h *ProductHandler) List(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	search := c.Query("q", "")
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	items, err := h.repo.List(c.Context(), search, limit, offset)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	total, err := h.repo.Count(c.Context(), search)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"data": items, "total": total})
}

// GetByID godoc
// @Summary      Get Product by ID
// @Description  Mengambil detail produk berdasarkan ID
// @Tags         Products
// @Produce      json
// @Param        id   path      int  true  "Product ID"
// @Success      200  {object}  model.ProductResponse
// @Failure      400  {object}  model.ErrorResponse
// @Failure      401  {object}  model.ErrorResponse
// @Failure      403  {object}  model.ErrorResponse
// @Failure      404  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/products/{id} [get]
func (h *ProductHandler) GetByID(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	item, err := h.repo.GetByID(c.Context(), id)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "product not found"})
	}
	return c.JSON(fiber.Map{"data": item})
}

// GetByBarcode godoc
// @Summary      Get Product by Barcode
// @Description  Mencari produk berdasarkan kode barcode
// @Tags         Products
// @Produce      json
// @Param        code  path      string  true  "Barcode produk"
// @Success      200   {object}  model.ProductResponse
// @Failure      401   {object}  model.ErrorResponse
// @Failure      403   {object}  model.ErrorResponse
// @Failure      404   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/products/barcode/{code} [get]
func (h *ProductHandler) GetByBarcode(c *fiber.Ctx) error {
	code := c.Params("code")
	item, err := h.repo.GetByBarcode(c.Context(), code)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "product not found"})
	}
	return c.JSON(fiber.Map{"data": item})
}

// Create godoc
// @Summary      Create Product
// @Description  Membuat produk baru
// @Tags         Products
// @Accept       json
// @Produce      json
// @Param        body  body      model.CreateProductRequest  true  "Data produk"
// @Success      201   {object}  model.IDResponse
// @Failure      400   {object}  model.ErrorResponse
// @Failure      401   {object}  model.ErrorResponse
// @Failure      403   {object}  model.ErrorResponse
// @Failure      500   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/products [post]
func (h *ProductHandler) Create(c *fiber.Ctx) error {
	var req model.CreateProductRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if req.SKU == "" || req.Name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "sku and name are required"})
	}
	id, err := h.repo.Create(c.Context(), req)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// Update godoc
// @Summary      Update Product
// @Description  Memperbarui data produk berdasarkan ID
// @Tags         Products
// @Accept       json
// @Produce      json
// @Param        id    path      int                         true  "Product ID"
// @Param        body  body      model.CreateProductRequest  true  "Data produk"
// @Success      200   {object}  model.StatusResponse
// @Failure      400   {object}  model.ErrorResponse
// @Failure      401   {object}  model.ErrorResponse
// @Failure      403   {object}  model.ErrorResponse
// @Failure      500   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/products/{id} [put]
func (h *ProductHandler) Update(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var req model.CreateProductRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if err := h.repo.Update(c.Context(), id, req); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

// Delete godoc
// @Summary      Delete Product
// @Description  Soft-delete produk berdasarkan ID
// @Tags         Products
// @Produce      json
// @Param        id   path      int  true  "Product ID"
// @Success      200  {object}  model.StatusResponse
// @Failure      400  {object}  model.ErrorResponse
// @Failure      401  {object}  model.ErrorResponse
// @Failure      403  {object}  model.ErrorResponse
// @Failure      500  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/products/{id} [delete]
func (h *ProductHandler) Delete(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	if err := h.repo.Delete(c.Context(), id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

// ExportProductsCSV exports up to 5000 products as a CSV file.
func (h *ProductHandler) ExportProductsCSV(c *fiber.Ctx) error {
	items, err := h.repo.List(c.Context(), "", 5000, 0)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	var sb strings.Builder
	w := csv.NewWriter(&sb)
	_ = w.Write([]string{"sku", "name", "price", "cost", "stock", "is_active"})
	for _, p := range items {
		_ = w.Write([]string{
			p.SKU,
			p.Name,
			p.Price.String(),
			p.Cost.String(),
			strconv.Itoa(p.Stock),
			strconv.FormatBool(p.IsActive),
		})
	}
	w.Flush()

	filename := "products_" + time.Now().Format("20060102") + ".csv"
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	return c.SendString(sb.String())
}

// ImportProductsCSV bulk-imports/upserts products from an uploaded CSV file.
func (h *ProductHandler) ImportProductsCSV(c *fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "file CSV wajib diunggah dengan field 'file'"})
	}
	if !strings.HasSuffix(strings.ToLower(fh.Filename), ".csv") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format file harus .csv"})
	}
	f, err := fh.Open()
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "gagal membaca file CSV"})
	}
	defer f.Close()

	reader := csv.NewReader(io.LimitReader(f, 10*1024*1024))
	records, err := reader.ReadAll()
	if err != nil || len(records) < 2 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "file CSV kosong atau format tidak valid"})
	}

	var products []model.Product
	for idx, row := range records {
		if idx == 0 {
			continue // skip header
		}
		if len(row) < 3 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "kolom minimal CSV: sku,name,price"})
		}
		sku := strings.TrimSpace(row[0])
		name := strings.TrimSpace(row[1])
		price, err := decimal.NewFromString(strings.TrimSpace(row[2]))
		if sku == "" || name == "" || err != nil || price.IsNegative() {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "baris CSV tidak valid (sku, name, price >= 0)"})
		}
		cost := decimal.Zero
		if len(row) > 3 && strings.TrimSpace(row[3]) != "" {
			if cVal, cErr := decimal.NewFromString(strings.TrimSpace(row[3])); cErr == nil && !cVal.IsNegative() {
				cost = cVal
			}
		}
		stock := 0
		if len(row) > 4 && strings.TrimSpace(row[4]) != "" {
			if sVal, sErr := strconv.Atoi(strings.TrimSpace(row[4])); sErr == nil && sVal >= 0 {
				stock = sVal
			}
		}
		active := true
		if len(row) > 5 && strings.TrimSpace(row[5]) != "" {
			active = strings.EqualFold(strings.TrimSpace(row[5]), "true") || strings.TrimSpace(row[5]) == "1"
		}
		products = append(products, model.Product{
			SKU:      sku,
			Name:     name,
			Price:    price,
			Cost:     cost,
			Stock:    stock,
			IsActive: active,
		})
	}

	count, err := h.repo.BulkUpsert(c.Context(), products)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "ok", "imported": count})
}
