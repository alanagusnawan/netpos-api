package handler

import (
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5"
	"github.com/netpos/kasir-api/internal/model"
	"github.com/netpos/kasir-api/internal/repository"
)

type TransactionHandler struct {
	repo *repository.TransactionRepo
}

func NewTransactionHandler(repo *repository.TransactionRepo) *TransactionHandler {
	return &TransactionHandler{repo: repo}
}

// Checkout godoc
// @Summary      POS Checkout
// @Description  Membuat transaksi penjualan baru secara atomic (potong stok dengan FOR UPDATE)
// @Tags         Transactions
// @Accept       json
// @Produce      json
// @Param        body  body      model.CheckoutRequest  true  "Data checkout"
// @Success      201   {object}  model.TransactionResponse
// @Failure      400   {object}  model.ErrorResponse
// @Failure      401   {object}  model.ErrorResponse
// @Failure      403   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/transactions/checkout [post]
func (h *TransactionHandler) Checkout(c *fiber.Ctx) error {
	var req model.CheckoutRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if len(req.Items) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "items cannot be empty"})
	}
	userID, _ := c.Locals("user_id").(int64)
	tx, err := h.repo.Checkout(c.Context(), userID, req)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"data": tx})
}

// List godoc
// @Summary      List Transactions
// @Description  Menampilkan daftar transaksi dengan pagination
// @Tags         Transactions
// @Produce      json
// @Param        limit   query     int  false  "Jumlah data per halaman (default 20, max 100)"
// @Param        offset  query     int  false  "Offset data (default 0)"
// @Success      200     {object}  model.TransactionListResponse
// @Failure      401     {object}  model.ErrorResponse
// @Failure      403     {object}  model.ErrorResponse
// @Failure      500     {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/transactions [get]
func (h *TransactionHandler) List(c *fiber.Ctx) error {
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	startDate := c.Query("start_date", "")
	endDate := c.Query("end_date", "")
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	items, err := h.repo.List(c.Context(), limit, offset, startDate, endDate)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": items})
}

// Get godoc
// @Summary      Get Transaction Detail
// @Description  Menampilkan satu transaksi beserta item-itemnya
// @Tags         Transactions
// @Produce      json
// @Param        id   path      int  true  "Transaction ID"
// @Success      200  {object}  model.TransactionDetail
// @Failure      404  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/transactions/{id} [get]
func (h *TransactionHandler) Get(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	detail, err := h.repo.GetByID(c.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "transaction not found"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"data": detail})
}

// Void godoc
// @Summary      Void Transaction
// @Description  Membatalkan transaksi dan mengembalikan stok ke inventory secara atomic
// @Tags         Transactions
// @Accept       json
// @Produce      json
// @Param        id    path      int                true   "Transaction ID"
// @Param        body  body      model.VoidRequest  false  "Alasan pembatalan"
// @Success      200   {object}  model.VoidResponse
// @Failure      400   {object}  model.ErrorResponse
// @Failure      401   {object}  model.ErrorResponse
// @Failure      403   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/transactions/{id}/void [post]
func (h *TransactionHandler) Void(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var body struct {
		Reason string `json:"reason"`
	}
	_ = c.BodyParser(&body)
	if body.Reason == "" {
		body.Reason = "void by cashier"
	}
	userID, _ := c.Locals("user_id").(int64)
	if err := h.repo.Void(c.Context(), id, userID, body.Reason); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "voided", "transaction_id": id})
}
