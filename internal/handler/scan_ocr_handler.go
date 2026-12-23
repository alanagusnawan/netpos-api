package handler

import (
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/netpos/kasir-api/internal/ai"
	"github.com/netpos/kasir-api/internal/ocr"
	"github.com/shopspring/decimal"
)

type ScanOCRHandler struct {
	pool    *pgxpool.Pool
	scanner *ai.ImageScanner
}

func NewScanOCRHandler(pool *pgxpool.Pool, scanner *ai.ImageScanner) *ScanOCRHandler {
	return &ScanOCRHandler{pool: pool, scanner: scanner}
}

// ScanProductImage godoc
// @Summary      Scan Product Image (ONNX)
// @Description  Ekstrak embedding gambar produk menggunakan ONNX MobileNetV3 dan cari kandidat produk
// @Tags         Products
// @Accept       multipart/form-data
// @Produce      json
// @Param        image  formData  file  true  "File gambar produk (jpg/png)"
// @Success      200    {object}  map[string]interface{}
// @Failure      400    {object}  model.ErrorResponse
// @Failure      500    {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/products/scan-image [post]
func (h *ScanOCRHandler) ScanProductImage(c *fiber.Ctx) error {
	fh, err := c.FormFile("image")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "image file is required"})
	}
	imgBytes, _, err := readValidatedImage(fh)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	vec, err := h.scanner.ExtractEmbedding(imgBytes)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	vecStr := formatPgVector(vec)
	rows, err := h.pool.Query(c.Context(), `
		SELECT
    p.id,
    p.sku,
    p.name,
    p.price,
    p.stock,
    COALESCE(NULLIF(p.image_url, ''), (SELECT image_url FROM product_images pi WHERE pi.product_id = p.id AND pi.is_primary = TRUE LIMIT 1), '') AS image_url,
    ROUND(
        ((1 - (pe.embedding <=> $1::vector)) * 100)::numeric,
        2
    ) AS similarity_percentage
FROM product_embeddings pe
JOIN products p ON p.id = pe.product_id
WHERE p.deleted_at IS NULL
  AND (pe.embedding <=> $1::vector) <= 0.50
ORDER BY pe.embedding <=> $1::vector
LIMIT 5
	`, vecStr)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type candidate struct {
		ID                   int64           `json:"id"`
		SKU                  string          `json:"sku"`
		Name                 string          `json:"name"`
		Price                decimal.Decimal `json:"price"`
		Stock                int             `json:"stock"`
		ImageURL             string          `json:"image_url"`
		SimilarityPercentage float64         `json:"similarity_percentage"`
	}
	candidates := make([]candidate, 0)
	for rows.Next() {
		var p candidate
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.ImageURL, &p.SimilarityPercentage); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		candidates = append(candidates, p)
	}

	if len(candidates) > 0 {
		if ocrRes, err := ocr.ParseReceiptImage(imgBytes); err == nil {
			ocrText := strings.ToLower(strings.TrimSpace(ocrRes.RawText))
			log.Printf("OCR text: %s", ocrText)

			if ocrText != "" {
				var filtered []candidate
				for _, p := range candidates {
					if nameMatchesOCR(p.Name, ocrText) {
						filtered = append(filtered, p)
					}
				}
				if len(filtered) > 0 {
					candidates = filtered
				}
			}
		}
	}

	return c.JSON(fiber.Map{
		"onnx_enabled":  h.scanner.Enabled(),
		"embedding_dim": len(vec),
		"candidates":    candidates,
	})
}

// OCRExpenseReceipt godoc
// @Summary      OCR Receipt for Expense
// @Description  Ekstrak daftar nama barang dan harga beli dari foto struk untuk direview/direvisi sebelum disimpan
// @Tags         Accounting
// @Accept       multipart/form-data
// @Produce      json
// @Param        image  formData  file  true  "Foto struk belanja (jpg/png)"
// @Success      200    {object}  ocr.ReceiptOCRResult
// @Failure      400    {object}  model.ErrorResponse
// @Failure      500    {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/expenses/ocr [post]
func (h *ScanOCRHandler) OCRExpenseReceipt(c *fiber.Ctx) error {
	fh, err := c.FormFile("image")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "image file is required"})
	}
	imgBytes, _, err := readValidatedImage(fh)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	res, err := ocr.ParseReceiptImage(imgBytes)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(res)
}

type ConfirmExpenseItem struct {
	ProductID *int64          `json:"product_id,omitempty"`
	SKU       string          `json:"sku,omitempty"`
	Name      string          `json:"name"`
	Qty       int             `json:"qty"`
	CostPrice decimal.Decimal `json:"cost_price"`
}

type ConfirmExpenseRequest struct {
	WarehouseID   int64                `json:"warehouse_id"`
	CategoryID    int64                `json:"category_id"`
	Description   string               `json:"description"`
	PaymentMethod string               `json:"payment_method"`
	Items         []ConfirmExpenseItem `json:"items"`
}

// ConfirmExpenseWithStock godoc
// @Summary      Confirm OCR Expense & Update Stock
// @Description  Menyimpan pengeluaran setelah direview/revisi sekaligus memasukkan/menambah stok barang ke products & inventory
// @Tags         Accounting
// @Accept       json
// @Produce      json
// @Param        body  body      ConfirmExpenseRequest  true  "Data pengeluaran & item barang hasil review"
// @Success      201   {object}  map[string]interface{}
// @Failure      400   {object}  model.ErrorResponse
// @Failure      500   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/expenses/confirm [post]
func (h *ScanOCRHandler) ConfirmExpenseWithStock(c *fiber.Ctx) error {
	var req ConfirmExpenseRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if len(req.Items) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "items cannot be empty"})
	}
	if req.WarehouseID == 0 {
		req.WarehouseID = 1
	}
	if req.CategoryID == 0 {
		req.CategoryID = 1
	}
	method := req.PaymentMethod
	if method == "" {
		method = "cash"
	}
	if !validPaymentMethods[method] {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid payment_method"})
	}

	userID, _ := c.Locals("user_id").(int64)

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	total := decimal.Zero
	for _, it := range req.Items {
		if it.Qty <= 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "item qty must be > 0"})
		}
		total = total.Add(it.CostPrice.Mul(decimal.NewFromInt(int64(it.Qty))))
	}

	var expNo string
	_ = tx.QueryRow(c.Context(), `SELECT next_sequence('expense')`).Scan(&expNo)

	desc := req.Description
	if desc == "" {
		desc = "Pembelian stok via OCR struk"
	}

	var expenseID int64
	if err := tx.QueryRow(c.Context(), `
		INSERT INTO expenses (expense_no, category_id, expense_date, description, amount,
		                      payment_method, warehouse_id, created_by)
		VALUES ($1, $2, CURRENT_DATE, $3, $4, $5, $6, $7)
		RETURNING id
	`, expNo, req.CategoryID, desc, total, method, req.WarehouseID, userID).Scan(&expenseID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	updatedProducts := make([]int64, 0, len(req.Items))
	for i, it := range req.Items {
		if it.CostPrice.IsNegative() {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "item cost_price cannot be negative"})
		}
		var prodID int64
		if it.ProductID != nil && *it.ProductID > 0 {
			prodID = *it.ProductID
		} else {
			err := tx.QueryRow(c.Context(), `
				SELECT id FROM products WHERE LOWER(name) = LOWER($1) AND deleted_at IS NULL LIMIT 1
			`, strings.TrimSpace(it.Name)).Scan(&prodID)
			if err != nil {
				sku := it.SKU
				if sku == "" {
					sku = fmt.Sprintf("OCR-%d-%d", expenseID, i+1)
				}
				if err := tx.QueryRow(c.Context(), `
					INSERT INTO products (sku, name, unit_id, price, cost, stock)
					VALUES ($1, $2, 1, $3, $4, 0)
					RETURNING id
				`, sku, it.Name, it.CostPrice, it.CostPrice).Scan(&prodID); err != nil {
					return internalError(c, "terjadi kesalahan pada server", err)
				}
			}
		}

		if _, err := tx.Exec(c.Context(), `
			UPDATE products SET cost = $1, updated_at = NOW() WHERE id = $2
		`, it.CostPrice, prodID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}

		before := 0
		oldAvg := decimal.Zero
		err := tx.QueryRow(c.Context(), `
			SELECT stock, COALESCE(avg_cost, 0)
			FROM inventory
			WHERE product_id = $1 AND warehouse_id = $2 AND variant_id IS NULL
			FOR UPDATE
		`, prodID, req.WarehouseID).Scan(&before, &oldAvg)
		if errors.Is(err, pgx.ErrNoRows) {
			before = 0
			_, err = tx.Exec(c.Context(), `
				INSERT INTO inventory (product_id, warehouse_id, stock, avg_cost)
				VALUES ($1, $2, $3, $4)
			`, prodID, req.WarehouseID, it.Qty, it.CostPrice)
		} else if err == nil {
			newAvg := it.CostPrice
			if before > 0 {
				totalQty := decimal.NewFromInt(int64(before + it.Qty))
				newAvg = oldAvg.Mul(decimal.NewFromInt(int64(before))).
					Add(it.CostPrice.Mul(decimal.NewFromInt(int64(it.Qty)))).
					Div(totalQty)
			}
			_, err = tx.Exec(c.Context(), `
				UPDATE inventory
				SET stock = stock + $1, avg_cost = $2, updated_at = NOW()
				WHERE product_id = $3 AND warehouse_id = $4 AND variant_id IS NULL
			`, it.Qty, newAvg, prodID, req.WarehouseID)
		}
		if err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}

		if _, err := tx.Exec(c.Context(), `
			INSERT INTO stock_movements
				(product_id, warehouse_id, type, qty, stock_before, stock_after,
				 unit_cost, reference_type, reference_id, note, created_by)
			VALUES ($1, $2, 'purchase_in', $3, $4, $5, $6, 'expense', $7, $8, $9)
		`, prodID, req.WarehouseID, it.Qty, before, before+it.Qty,
			it.CostPrice, expenseID, desc, userID); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		updatedProducts = append(updatedProducts, prodID)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"expense_id":       expenseID,
		"expense_no":       expNo,
		"total_amount":     total,
		"updated_products": updatedProducts,
	})
}

func formatPgVector(vec []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, v := range vec {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(v), 'f', 6, 32))
	}
	b.WriteByte(']')
	return b.String()
}

// UploadProductImage godoc
// @Summary      Upload gambar produk dan simpan embedding pgvector
// @Tags         Products
// @Accept       multipart/form-data
// @Produce      json
// @Param        id     path      int   true  "ID Produk"
// @Param        image  formData  file  true  "File gambar produk (jpg/png)"
// @Success      200    {object}  map[string]any
// @Failure      400    {object}  map[string]string
// @Failure      500    {object}  map[string]string
// @Security     BearerAuth
// @Router       /api/products/{id}/image [post]
func (h *ScanOCRHandler) UploadProductImage(c *fiber.Ctx) error {
	productID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || productID <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid product id"})
	}

	fh, err := c.FormFile("image")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "image file is required"})
	}
	imgBytes, safeExt, err := readValidatedImage(fh)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	ext := safeExt
	dir := filepath.Join("uploads", "products")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	filename := fmt.Sprintf("product_%d_%d%s", productID, time.Now().UnixMilli(), ext)
	fullPath := filepath.Join(dir, filename)
	if err := os.WriteFile(fullPath, imgBytes, 0o644); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	imageURL := "/uploads/products/" + filename
	if _, err := h.pool.Exec(c.Context(), `
		UPDATE products SET image_url = $1, updated_at = NOW()
		WHERE id = $2 AND deleted_at IS NULL
	`, imageURL, productID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	embeddingSaved := false
	var embeddingErr string
	if vec, err := h.scanner.ExtractEmbedding(imgBytes); err != nil {
		embeddingErr = err.Error()
	} else if len(vec) > 0 {
		vecStr := formatPgVector(vec)
		_, _ = h.pool.Exec(c.Context(), `DELETE FROM product_embeddings WHERE product_id = $1`, productID)
		if _, err := h.pool.Exec(c.Context(), `
			INSERT INTO product_embeddings (product_id, embedding)
			VALUES ($1, $2::vector)
		`, productID, vecStr); err != nil {
			embeddingErr = err.Error()
		} else {
			embeddingSaved = true
		}
	}

	return c.JSON(fiber.Map{
		"image_url":       imageURL,
		"embedding_saved": embeddingSaved,
		"embedding_error": embeddingErr,
	})
}

func nameMatchesOCR(productName, ocrText string) bool {
	for _, word := range strings.Fields(strings.ToLower(productName)) {
		w := strings.Trim(word, ".,-_()[]")
		if len(w) >= 3 && strings.Contains(ocrText, w) {
			return true
		}
	}
	return false
}

const maxImageUploadBytes = 10 * 1024 * 1024 // 10 MB

// readValidatedImage validates image size and actual MIME content type (JPEG/PNG/WebP),
// returning the raw bytes and a safe canonical file extension.
func readValidatedImage(fh *multipart.FileHeader) ([]byte, string, error) {
	if fh.Size > maxImageUploadBytes {
		return nil, "", errors.New("ukuran gambar maksimal 10MB")
	}
	f, err := fh.Open()
	if err != nil {
		return nil, "", errors.New("gagal membaca file gambar")
	}
	defer f.Close()

	imgBytes, err := io.ReadAll(io.LimitReader(f, maxImageUploadBytes+1))
	if err != nil {
		return nil, "", errors.New("gagal membaca file gambar")
	}
	if int64(len(imgBytes)) > maxImageUploadBytes {
		return nil, "", errors.New("ukuran gambar maksimal 10MB")
	}

	ct := http.DetectContentType(imgBytes)
	switch ct {
	case "image/jpeg":
		return imgBytes, ".jpg", nil
	case "image/png":
		return imgBytes, ".png", nil
	case "image/webp":
		return imgBytes, ".webp", nil
	default:
		return nil, "", fmt.Errorf("format gambar tidak didukung (%s); gunakan JPEG, PNG, atau WebP", ct)
	}
}
