package handler

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/netpos/kasir-api/internal/model"
	"github.com/netpos/kasir-api/internal/repository"
)

type InventoryHandler struct {
	repo *repository.InventoryRepo
}

func NewInventoryHandler(repo *repository.InventoryRepo) *InventoryHandler {
	return &InventoryHandler{repo: repo}
}

// ListWarehouses godoc
// @Summary      List Warehouses
// @Description  Menampilkan daftar gudang aktif
// @Tags         Inventory
// @Produce      json
// @Success      200  {object}  model.WarehouseListResponse
// @Failure      401  {object}  model.ErrorResponse
// @Failure      403  {object}  model.ErrorResponse
// @Failure      500  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/warehouses [get]
func (h *InventoryHandler) ListWarehouses(c *fiber.Ctx) error {
	items, err := h.repo.ListWarehouses(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": items})
}

// ListAdjustmentReasons godoc
// @Summary      List Stock Adjustment Reasons
// @Description  Menampilkan alasan penyesuaian stok yang aktif
// @Tags         Inventory
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/stock-adjustment-reasons [get]
func (h *InventoryHandler) ListAdjustmentReasons(c *fiber.Ctx) error {
	rows, err := h.repo.ListAdjustmentReasons(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": rows})
}

// ListInventory godoc
// @Summary      List Inventory
// @Description  Menampilkan daftar stok produk per gudang
// @Tags         Inventory
// @Produce      json
// @Param        warehouse_id  query     int  false  "Filter ID gudang (0 = semua)"
// @Param        limit         query     int  false  "Jumlah data per halaman (default 20, max 100)"
// @Param        offset        query     int  false  "Offset data (default 0)"
// @Success      200           {object}  model.InventoryListResponse
// @Failure      401           {object}  model.ErrorResponse
// @Failure      403           {object}  model.ErrorResponse
// @Failure      500           {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/inventory [get]
func (h *InventoryHandler) ListInventory(c *fiber.Ctx) error {
	whID, _ := strconv.ParseInt(c.Query("warehouse_id", "0"), 10, 64)
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	items, err := h.repo.ListInventory(c.Context(), whID, limit, offset)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	total, err := h.repo.CountInventory(c.Context(), whID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": items, "total": total})
}

// AdjustStock godoc
// @Summary      Adjust Stock
// @Description  Menyesuaikan stok produk di gudang tertentu
// @Tags         Inventory
// @Accept       json
// @Produce      json
// @Param        body  body      model.StockAdjustRequest  true  "Data penyesuaian stok"
// @Success      200   {object}  model.StatusResponse
// @Failure      400   {object}  model.ErrorResponse
// @Failure      401   {object}  model.ErrorResponse
// @Failure      403   {object}  model.ErrorResponse
// @Failure      500   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/inventory/adjust [post]
func (h *InventoryHandler) AdjustStock(c *fiber.Ctx) error {
	var req model.StockAdjustRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	userID, _ := c.Locals("user_id").(int64)
	if err := h.repo.AdjustStock(c.Context(), userID, req); err != nil {
		if errors.Is(err, repository.ErrInsufficientStock) {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "stok tidak mencukupi"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "adjusted"})
}
