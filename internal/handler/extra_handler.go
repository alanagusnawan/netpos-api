package handler

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type ExtraHandler struct {
	pool *pgxpool.Pool
}

func NewExtraHandler(pool *pgxpool.Pool) *ExtraHandler {
	return &ExtraHandler{pool: pool}
}

// ListExpenses godoc
// @Summary      List Expenses
// @Description  Menampilkan daftar pengeluaran operasional
// @Tags         Accounting
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Failure      500  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/expenses [get]
func (h *ExtraHandler) ListExpenses(c *fiber.Ctx) error {
	categoryID, _ := strconv.ParseInt(c.Query("category_id", "0"), 10, 64)
	rows, err := h.pool.Query(c.Context(), `
		SELECT e.id, e.expense_no, COALESCE(e.description, ''), e.amount, e.status::text,
		       e.expense_date::text, e.payment_method::text, e.category_id,
		       COALESCE(ec.name, ''), COALESCE(e.warehouse_id, 0),
		       COALESCE(w.name, '')
		FROM expenses e
		LEFT JOIN expense_categories ec ON ec.id = e.category_id
		LEFT JOIN warehouses w ON w.id = e.warehouse_id
		WHERE ($1 = 0 OR e.category_id = $1)
		ORDER BY e.id DESC
		LIMIT 50
	`, categoryID)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type exp struct {
		ID            int64           `json:"id"`
		ExpenseNo     string          `json:"expense_no"`
		Description   string          `json:"description"`
		Amount        decimal.Decimal `json:"amount"`
		Status        string          `json:"status"`
		ExpenseDate   string          `json:"expense_date"`
		PaymentMethod string          `json:"payment_method"`
		CategoryID    int64           `json:"category_id"`
		CategoryName  string          `json:"category_name"`
		WarehouseID   int64           `json:"warehouse_id"`
		WarehouseName string          `json:"warehouse_name"`
	}
	var items []exp
	for rows.Next() {
		var e exp
		if err := rows.Scan(&e.ID, &e.ExpenseNo, &e.Description, &e.Amount, &e.Status,
			&e.ExpenseDate, &e.PaymentMethod, &e.CategoryID, &e.CategoryName,
			&e.WarehouseID, &e.WarehouseName); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		items = append(items, e)
	}
	return c.JSON(fiber.Map{"data": items})
}

// WAReceipt godoc
// @Summary      Generate WhatsApp Receipt Link
// @Description  Membuat deep link wa.me untuk mengirim struk transaksi ke pelanggan
// @Tags         Integrations
// @Produce      json
// @Param        id     path      int     true   "Transaction ID"
// @Param        phone  query     string  false  "Nomor HP tujuan (contoh 628123456789)"
// @Success      200    {object}  map[string]interface{}
// @Failure      400    {object}  model.ErrorResponse
// @Failure      404    {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/wa/receipt/{id} [get]
func (h *ExtraHandler) WAReceipt(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var invoiceNo string
	var total decimal.Decimal
	if err := h.pool.QueryRow(c.Context(), `SELECT invoice_no, total FROM transactions WHERE id = $1`, id).Scan(&invoiceNo, &total); err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "transaction not found"})
	}

	rawPhone := c.Query("phone", "")
	var digits strings.Builder
	for _, r := range rawPhone {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	phone := digits.String()
	if strings.HasPrefix(phone, "0") {
		phone = "62" + phone[1:]
	}
	msg := fmt.Sprintf("Terima kasih telah berbelanja! Struk %s total Rp %s", invoiceNo, total.String())
	waURL := fmt.Sprintf("https://wa.me/%s?text=%s", phone, url.QueryEscape(msg))
	return c.JSON(fiber.Map{
		"invoice_no": invoiceNo,
		"wa_url":     waURL,
	})
}

// CreateExpense godoc
// @Summary      Create Expense
// @Description  Mencatat pengeluaran operasional baru
// @Tags         Accounting
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Data pengeluaran"
// @Success      201   {object}  model.IDResponse
// @Failure      400   {object}  model.ErrorResponse
// @Failure      500   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/expenses [post]
var validPaymentMethods = map[string]bool{
	"cash": true, "qris": true, "debit": true, "credit": true,
	"ewallet": true, "transfer": true, "store_credit": true,
	"gift_card": true, "member_points": true,
}

func (h *ExtraHandler) CreateExpense(c *fiber.Ctx) error {
	var body struct {
		StoreID       int64           `json:"store_id"`
		CategoryID    int64           `json:"category_id"`
		Description   string          `json:"description"`
		Amount        decimal.Decimal `json:"amount"`
		PaymentMethod string          `json:"payment_method"`
		ExpenseDate   string          `json:"expense_date"`
		WarehouseID   int64           `json:"warehouse_id"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if body.Amount.LessThanOrEqual(decimal.Zero) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "amount must be greater than 0"})
	}
	if body.StoreID == 0 {
		body.StoreID = 1
	}
	if body.CategoryID == 0 {
		body.CategoryID = 1
	}
	method := body.PaymentMethod
	if method == "" {
		method = "cash"
	}
	if !validPaymentMethods[method] {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid payment_method"})
	}
	userID, _ := c.Locals("user_id").(int64)
	var closedCount int
	if err := h.pool.QueryRow(c.Context(), `
		SELECT COUNT(*) FROM fiscal_periods
		WHERE status = 'closed'
		  AND COALESCE(NULLIF($1, '')::date, CURRENT_DATE) BETWEEN start_date AND end_date
	`, body.ExpenseDate).Scan(&closedCount); err == nil && closedCount > 0 {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "periode fiskal untuk tanggal ini sudah ditutup"})
	}
	var expNo string
	_ = h.pool.QueryRow(c.Context(), `SELECT next_sequence('expense')`).Scan(&expNo)

	var id int64
	err := h.pool.QueryRow(c.Context(), `
		INSERT INTO expenses (expense_no, category_id, expense_date, description, amount,
		                      payment_method, warehouse_id, created_by)
		VALUES ($1, $2, COALESCE(NULLIF($3, '')::date, CURRENT_DATE), $4, $5, $6, NULLIF($7, 0), $8)
		RETURNING id
	`, expNo, body.CategoryID, body.ExpenseDate, body.Description, body.Amount,
		method, body.WarehouseID, userID).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id, "expense_no": expNo})
}
