package handler

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/netpos/kasir-api/internal/model"
	"github.com/netpos/kasir-api/internal/repository"
	"github.com/shopspring/decimal"
)

type ShiftHandler struct {
	repo *repository.ShiftRepo
}

func NewShiftHandler(repo *repository.ShiftRepo) *ShiftHandler {
	return &ShiftHandler{repo: repo}
}

// Current godoc
// @Summary      Get Current Shift
// @Description  Mengambil shift kasir yang sedang terbuka
// @Tags         Shifts
// @Produce      json
// @Success      200  {object}  model.ShiftResponse
// @Failure      401  {object}  model.ErrorResponse
// @Failure      404  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/shifts/current [get]
func (h *ShiftHandler) Current(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(int64)
	s, err := h.repo.GetCurrent(c.Context(), userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "no open shift"})
	}
	return c.JSON(fiber.Map{"data": s})
}

// Open godoc
// @Summary      Open Shift
// @Description  Membuka shift kasir baru
// @Tags         Shifts
// @Accept       json
// @Produce      json
// @Param        body  body      model.OpenShiftRequest  true  "Data pembukaan shift"
// @Success      201   {object}  model.IDResponse
// @Failure      400   {object}  model.ErrorResponse
// @Failure      401   {object}  model.ErrorResponse
// @Failure      500   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/shifts/open [post]
func (h *ShiftHandler) Open(c *fiber.Ctx) error {
	var req model.OpenShiftRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	userID, _ := c.Locals("user_id").(int64)
	id, err := h.repo.Open(c.Context(), userID, req)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNegativeCash):
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		case errors.Is(err, repository.ErrShiftAlreadyOpen):
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
		default:
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// Close godoc
// @Summary      Close Shift
// @Description  Menutup shift kasir yang sedang terbuka
// @Tags         Shifts
// @Accept       json
// @Produce      json
// @Param        body  body      model.CloseShiftRequest  true  "Data penutupan shift"
// @Success      200   {object}  model.ShiftCloseResponse
// @Failure      400   {object}  model.ErrorResponse
// @Failure      401   {object}  model.ErrorResponse
// @Failure      404   {object}  model.ErrorResponse
// @Failure      500   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/shifts/close [post]
func (h *ShiftHandler) Close(c *fiber.Ctx) error {
	var req model.CloseShiftRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	userID, _ := c.Locals("user_id").(int64)
	s, err := h.repo.GetCurrent(c.Context(), userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "no open shift"})
	}
	if err := h.repo.Close(c.Context(), s.ID, req); err != nil {
		switch {
		case errors.Is(err, repository.ErrNegativeCash):
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		case errors.Is(err, repository.ErrShiftNotOpen):
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
		default:
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}
	return c.JSON(fiber.Map{"status": "closed", "shift_id": s.ID})
}

// CashMovement records a mid-shift cash-in or cash-out movement.
func (h *ShiftHandler) CashMovement(c *fiber.Ctx) error {
	var body struct {
		Type   string          `json:"type"`
		Amount decimal.Decimal `json:"amount"`
		Reason string          `json:"reason"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	moveType := strings.ToLower(strings.TrimSpace(body.Type))
	if moveType != "in" && moveType != "out" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "type harus 'in' atau 'out'"})
	}
	if !body.Amount.IsPositive() {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "amount harus > 0"})
	}
	if h.repo == nil {
		return internalError(c, "terjadi kesalahan pada server", errors.New("shift repo is nil"))
	}
	userID, _ := c.Locals("user_id").(int64)
	s, err := h.repo.GetCurrent(c.Context(), userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "no open shift"})
	}
	id, err := h.repo.RecordCashMovement(c.Context(), s.ID, userID, moveType, body.Amount, strings.TrimSpace(body.Reason))
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id, "type": moveType, "amount": body.Amount})
}

// ListCashMovements lists cash-in and cash-out movements for the current open shift.
func (h *ShiftHandler) ListCashMovements(c *fiber.Ctx) error {
	if h.repo == nil {
		return internalError(c, "terjadi kesalahan pada server", errors.New("shift repo is nil"))
	}
	userID, _ := c.Locals("user_id").(int64)
	s, err := h.repo.GetCurrent(c.Context(), userID)
	if err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "no open shift"})
	}
	items, err := h.repo.ListCashMovements(c.Context(), s.ID)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"data": items})
}
