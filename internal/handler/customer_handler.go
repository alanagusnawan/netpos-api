package handler

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/netpos/kasir-api/internal/model"
	"github.com/netpos/kasir-api/internal/repository"
)

type CustomerHandler struct {
	repo *repository.CustomerRepo
}

func NewCustomerHandler(repo *repository.CustomerRepo) *CustomerHandler {
	return &CustomerHandler{repo: repo}
}

// List godoc
// @Summary      List Customers
// @Description  Menampilkan daftar pelanggan aktif dengan pencarian dan pagination
// @Tags         Customers
// @Produce      json
// @Param        q       query     string  false  "Kata kunci pencarian (nama atau telepon)"
// @Param        limit   query     int     false  "Jumlah data per halaman (default 20, max 100)"
// @Param        offset  query     int     false  "Offset data (default 0)"
// @Success      200     {object}  model.CustomerListResponse
// @Failure      401     {object}  model.ErrorResponse
// @Failure      403     {object}  model.ErrorResponse
// @Failure      500     {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/customers [get]
func (h *CustomerHandler) List(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	search := c.Query("q", "")
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	items, err := h.repo.List(c.Context(), search, limit, offset)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": items})
}

// Create godoc
// @Summary      Create Customer
// @Description  Menambahkan pelanggan baru
// @Tags         Customers
// @Accept       json
// @Produce      json
// @Param        body  body      model.CreateCustomerRequest  true  "Data pelanggan"
// @Success      201   {object}  model.IDResponse
// @Failure      400   {object}  model.ErrorResponse
// @Failure      401   {object}  model.ErrorResponse
// @Failure      403   {object}  model.ErrorResponse
// @Failure      500   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/customers [post]
func (h *CustomerHandler) Create(c *fiber.Ctx) error {
	var req model.CreateCustomerRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if req.Name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name is required"})
	}
	id, err := h.repo.Create(c.Context(), req)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}
