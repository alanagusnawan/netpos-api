package handler

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type CRMFinanceHandler struct {
	pool *pgxpool.Pool
}

func NewCRMFinanceHandler(pool *pgxpool.Pool) *CRMFinanceHandler {
	return &CRMFinanceHandler{pool: pool}
}

// UpdateCustomer godoc
// @Summary      Update Customer
// @Tags         Customers
// @Accept       json
// @Produce      json
// @Param        id    path      int                     true  "Customer ID"
// @Param        body  body      map[string]interface{}  true  "Customer"
// @Success      200   {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/customers/{id} [put]
func (h *CRMFinanceHandler) UpdateCustomer(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Name  string `json:"name"`
		Phone string `json:"phone"`
		Email string `json:"email"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	_, err := h.pool.Exec(c.Context(), `
		UPDATE customers
		SET name = COALESCE(NULLIF($1,''), name),
		    phone = COALESCE(NULLIF($2,''), phone),
		    email = COALESCE(NULLIF($3,''), email),
		    updated_at = NOW()
		WHERE id = $4 AND is_active = TRUE
	`, body.Name, body.Phone, body.Email, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

// DeleteCustomer godoc
// @Summary      Delete Customer
// @Tags         Customers
// @Produce      json
// @Param        id   path      int  true  "Customer ID"
// @Success      200  {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/customers/{id} [delete]
func (h *CRMFinanceHandler) DeleteCustomer(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	_, err := h.pool.Exec(c.Context(), `UPDATE customers SET is_active = FALSE, updated_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

// ListCustomerAddresses godoc
// @Summary      List Customer Addresses
// @Tags         Customers
// @Produce      json
// @Param        id   path      int  true  "Customer ID"
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/customers/{id}/addresses [get]
func (h *CRMFinanceHandler) ListCustomerAddresses(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	rows, err := h.pool.Query(c.Context(), `SELECT id, label, COALESCE(address,''), COALESCE(city,''), is_default FROM customer_addresses WHERE customer_id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID          int64  `json:"id"`
		Label       string `json:"label"`
		AddressLine string `json:"address_line"`
		City        string `json:"city"`
		IsDefault   bool   `json:"is_default"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Label, &it.AddressLine, &it.City, &it.IsDefault) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// BalanceSheet godoc
// @Summary      Balance Sheet Report
// @Tags         Reports
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/reports/balance-sheet [get]
func (h *CRMFinanceHandler) BalanceSheet(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT coa.account_type::text, COALESCE(SUM(jl.debit - jl.credit), 0)
		FROM chart_of_accounts coa
		LEFT JOIN journal_lines jl ON jl.account_id = coa.id
		WHERE coa.account_type IN ('asset', 'liability', 'equity')
		GROUP BY coa.account_type
	`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	out := map[string]decimal.Decimal{}
	for rows.Next() {
		var t string
		var val decimal.Decimal
		if rows.Scan(&t, &val) == nil {
			out[t] = val
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListBankAccounts godoc
// @Summary      List Bank Accounts
// @Tags         Accounting
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/bank-accounts [get]
func (h *CRMFinanceHandler) ListBankAccounts(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT b.id, b.bank_name, b.account_no, b.account_name, b.account_type,
		       COALESCE((SELECT d.balance FROM bank_daily_balances d WHERE d.bank_account_id = b.id ORDER BY d.balance_date DESC, d.id DESC LIMIT 1), 0) AS current_balance
		FROM bank_accounts b
		WHERE b.is_active = TRUE
		ORDER BY b.id ASC
	`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID            int64           `json:"id"`
		BankName      string          `json:"bank_name"`
		AccountNumber string          `json:"account_number"`
		AccountHolder string          `json:"account_holder"`
		AccountType   string          `json:"account_type"`
		Balance       decimal.Decimal `json:"current_balance"`
	}
	out := make([]item, 0)
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.BankName, &it.AccountNumber, &it.AccountHolder, &it.AccountType, &it.Balance) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

func (h *CRMFinanceHandler) CreateBankAccount(c *fiber.Ctx) error {
	var body struct {
		BankName      string `json:"bank_name"`
		AccountNumber string `json:"account_number"`
		AccountHolder string `json:"account_holder"`
		AccountType   string `json:"account_type"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	if body.BankName == "" || body.AccountNumber == "" || body.AccountHolder == "" {
		return c.Status(400).JSON(fiber.Map{"error": "bank_name, account_number, dan account_holder wajib diisi"})
	}
	if body.AccountType == "" {
		body.AccountType = "bank"
	}
	var id int64
	err := h.pool.QueryRow(c.Context(),
		`INSERT INTO bank_accounts (bank_name, account_no, account_name, account_type) VALUES ($1, $2, $3, $4) RETURNING id`,
		body.BankName, body.AccountNumber, body.AccountHolder, body.AccountType,
	).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *CRMFinanceHandler) UpdateBankAccount(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid id"})
	}
	var body struct {
		BankName      string `json:"bank_name"`
		AccountNumber string `json:"account_number"`
		AccountHolder string `json:"account_holder"`
		AccountType   string `json:"account_type"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	if body.AccountType == "" {
		body.AccountType = "bank"
	}
	_, err = h.pool.Exec(c.Context(),
		`UPDATE bank_accounts SET bank_name=$1, account_no=$2, account_name=$3, account_type=$4 WHERE id=$5`,
		body.BankName, body.AccountNumber, body.AccountHolder, body.AccountType, id,
	)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"message": "updated"})
}

func (h *CRMFinanceHandler) DeleteBankAccount(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid id"})
	}
	_, err = h.pool.Exec(c.Context(), `UPDATE bank_accounts SET is_active = FALSE WHERE id=$1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *CRMFinanceHandler) RecordBankBalance(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid id"})
	}
	var body struct {
		Balance     decimal.Decimal `json:"balance"`
		BalanceDate string          `json:"balance_date"`
		Note        string          `json:"note"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	if body.Balance.IsNegative() {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "saldo tidak boleh negatif"})
	}
	_, err = h.pool.Exec(c.Context(), `
		INSERT INTO bank_daily_balances (bank_account_id, balance_date, balance, note)
		VALUES ($1, COALESCE(NULLIF($2, '')::date, (now() AT TIME ZONE 'Asia/Jakarta')::date), $3, $4)
		ON CONFLICT (bank_account_id, balance_date)
		DO UPDATE SET balance = EXCLUDED.balance, note = EXCLUDED.note, updated_at = now()
	`, id, body.BalanceDate, body.Balance, body.Note)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"message": "saved"})
}

func (h *CRMFinanceHandler) BankDailyReport(c *fiber.Ctx) error {
	startDate := c.Query("start_date", "")
	endDate := c.Query("end_date", "")
	rows, err := h.pool.Query(c.Context(), `
		WITH daily AS (
			SELECT d.balance_date, SUM(d.balance) AS total_balance
			FROM bank_daily_balances d
			JOIN bank_accounts b ON b.id = d.bank_account_id AND b.is_active = TRUE
			GROUP BY d.balance_date
		),
		with_diff AS (
			SELECT balance_date,
			       total_balance,
			       total_balance - COALESCE(LAG(total_balance) OVER (ORDER BY balance_date ASC), total_balance) AS diff
			FROM daily
		)
		SELECT w.balance_date::text,
		       w.total_balance,
		       w.diff,
		       COALESCE((
		           SELECT SUM(t.total)
		           FROM transactions t
		           WHERE t.status = 'completed'
		             AND t.payment_type IN ('qris', 'debit')
		             AND (t.created_at AT TIME ZONE 'Asia/Jakarta')::date = w.balance_date
		       ), 0) AS non_cash_sales
		FROM with_diff w
		WHERE ($1 = '' OR w.balance_date >= $1::date)
		  AND ($2 = '' OR w.balance_date <= $2::date)
		ORDER BY w.balance_date DESC
		LIMIT 365
	`, startDate, endDate)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		BalanceDate  string          `json:"balance_date"`
		TotalBalance decimal.Decimal `json:"total_balance"`
		Diff         decimal.Decimal `json:"diff"`
		NonCashSales decimal.Decimal `json:"non_cash_sales"`
	}
	out := make([]item, 0)
	for rows.Next() {
		var it item
		if rows.Scan(&it.BalanceDate, &it.TotalBalance, &it.Diff, &it.NonCashSales) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

func (h *CRMFinanceHandler) BankDailyBreakdown(c *fiber.Ctx) error {
	dateStr := c.Params("date")
	rows, err := h.pool.Query(c.Context(), `
		SELECT b.id, b.bank_name, b.account_no, COALESCE(d.balance, 0), COALESCE(d.note, '')
		FROM bank_accounts b
		LEFT JOIN bank_daily_balances d
		  ON d.bank_account_id = b.id AND d.balance_date = $1::date
		WHERE b.is_active = TRUE
		ORDER BY b.id ASC
	`, dateStr)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID            int64           `json:"id"`
		BankName      string          `json:"bank_name"`
		AccountNumber string          `json:"account_number"`
		Balance       decimal.Decimal `json:"balance"`
		Note          string          `json:"note"`
	}
	out := make([]item, 0)
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.BankName, &it.AccountNumber, &it.Balance, &it.Note) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

func (h *CRMFinanceHandler) TransferBankBalance(c *fiber.Ctx) error {
	var body struct {
		FromAccountID int64           `json:"from_account_id"`
		ToAccountID   int64           `json:"to_account_id"`
		Amount        decimal.Decimal `json:"amount"`
		Note          string          `json:"note"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	if body.FromAccountID == 0 || body.ToAccountID == 0 || body.FromAccountID == body.ToAccountID || !body.Amount.IsPositive() {
		return c.Status(400).JSON(fiber.Map{"error": "rekening asal, tujuan (berbeda), dan nominal > 0 wajib diisi"})
	}
	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	_, err = tx.Exec(c.Context(), `
		INSERT INTO bank_transfers (from_account_id, to_account_id, amount, transfer_date, note)
		VALUES ($1, $2, $3, (now() AT TIME ZONE 'Asia/Jakarta')::date, $4)
	`, body.FromAccountID, body.ToAccountID, body.Amount, body.Note)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	adjust := func(accID int64, delta decimal.Decimal) error {
		_, e := tx.Exec(c.Context(), `
			INSERT INTO bank_daily_balances (bank_account_id, balance_date, balance, note)
			VALUES (
				$1,
				(now() AT TIME ZONE 'Asia/Jakarta')::date,
				COALESCE((SELECT balance FROM bank_daily_balances WHERE bank_account_id = $1 ORDER BY balance_date DESC, id DESC LIMIT 1), 0) + $2,
				$3
			)
			ON CONFLICT (bank_account_id, balance_date)
			DO UPDATE SET balance = bank_daily_balances.balance + $2, updated_at = now()
		`, accID, delta, body.Note)
		return e
	}
	if err := adjust(body.FromAccountID, body.Amount.Neg()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if err := adjust(body.ToAccountID, body.Amount); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"message": "transferred"})
}

func (h *CRMFinanceHandler) SalesAnalytics(c *fiber.Ctx) error {
	period := c.Query("period", "daily")
	trunc := "day"
	limit := 14
	if period == "weekly" {
		trunc = "week"
		limit = 12
	} else if period == "monthly" {
		trunc = "month"
		limit = 12
	}

	rows, err := h.pool.Query(c.Context(), `
		SELECT to_char(date_trunc($1, created_at AT TIME ZONE 'Asia/Jakarta'), 'YYYY-MM-DD') AS label,
		       COALESCE(SUM(total), 0) AS revenue,
		       COUNT(*) AS tx_count
		FROM transactions
		WHERE status = 'completed'
		GROUP BY 1
		ORDER BY 1 DESC
		LIMIT $2
	`, trunc, limit)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type point struct {
		Label   string          `json:"label"`
		Revenue decimal.Decimal `json:"revenue"`
		TxCount int64           `json:"tx_count"`
	}
	series := make([]point, 0)
	for rows.Next() {
		var p point
		if rows.Scan(&p.Label, &p.Revenue, &p.TxCount) == nil {
			series = append(series, p)
		}
	}

	topRows, err := h.pool.Query(c.Context(), `
		SELECT p.name, SUM(ti.qty) AS total_qty, COALESCE(SUM(ti.subtotal), 0) AS total_sales
		FROM transaction_items ti
		JOIN transactions t ON t.id = ti.transaction_id AND t.status = 'completed'
		JOIN products p ON p.id = ti.product_id
		GROUP BY p.id, p.name
		ORDER BY total_qty DESC
		LIMIT 10
	`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer topRows.Close()
	type topItem struct {
		Name       string          `json:"name"`
		TotalQty   int64           `json:"total_qty"`
		TotalSales decimal.Decimal `json:"total_sales"`
	}
	topProducts := make([]topItem, 0)
	for topRows.Next() {
		var tp topItem
		if topRows.Scan(&tp.Name, &tp.TotalQty, &tp.TotalSales) == nil {
			topProducts = append(topProducts, tp)
		}
	}

	var grossRevenue, grossCost decimal.Decimal
	_ = h.pool.QueryRow(c.Context(), `
		SELECT COALESCE(SUM(ti.subtotal), 0), COALESCE(SUM(ti.qty * p.cost), 0)
		FROM transaction_items ti
		JOIN transactions t ON t.id = ti.transaction_id AND t.status = 'completed'
		JOIN products p ON p.id = ti.product_id
	`).Scan(&grossRevenue, &grossCost)

	return c.JSON(fiber.Map{
		"series":       series,
		"top_products": topProducts,
		"gross_profit": grossRevenue.Sub(grossCost),
		"total_sales":  grossRevenue,
	})
}

func (h *CRMFinanceHandler) ApplyPromotion(c *fiber.Ctx) error {
	var body struct {
		Code  string          `json:"code"`
		Total decimal.Decimal `json:"total"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	body.Code = strings.TrimSpace(body.Code)
	if body.Code == "" || !body.Total.IsPositive() {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "kode promo dan total > 0 wajib diisi"})
	}
	var promoType string
	var value, minPurchase decimal.Decimal
	var name string
	err := h.pool.QueryRow(c.Context(), `
		SELECT name, type, value, COALESCE(min_purchase, 0)
		FROM promotions
		WHERE UPPER(code) = UPPER($1) AND is_active = TRUE
		  AND (start_date IS NULL OR start_date <= CURRENT_DATE)
		  AND (end_date IS NULL OR end_date >= CURRENT_DATE)
		LIMIT 1
	`, body.Code).Scan(&name, &promoType, &value, &minPurchase)
	if err != nil {
		return c.Status(404).JSON(fiber.Map{"error": "Kode promo tidak ditemukan atau tidak aktif"})
	}
	if body.Total.LessThan(minPurchase) {
		return c.Status(400).JSON(fiber.Map{"error": "Total belanja belum memenuhi minimum promo"})
	}
	discount := value
	if promoType == "percentage" || promoType == "percent" {
		discount = body.Total.Mul(value).Div(decimal.NewFromInt(100))
	}
	if discount.GreaterThan(body.Total) {
		discount = body.Total
	}
	return c.JSON(fiber.Map{
		"name":     name,
		"discount": discount,
	})
}

// ListDailyClosings godoc
// @Summary      List Daily Closings
// @Tags         Accounting
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/daily-closings [get]
func (h *CRMFinanceHandler) ListDailyClosings(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, closing_date::text, total_net_sales, total_refunds FROM daily_closings ORDER BY id DESC LIMIT 30`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID            int64           `json:"id"`
		ClosingDate   string          `json:"closing_date"`
		TotalSales    decimal.Decimal `json:"total_sales"`
		TotalExpenses decimal.Decimal `json:"total_expenses"`
	}
	out := make([]item, 0)
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.ClosingDate, &it.TotalSales, &it.TotalExpenses) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListWATemplates godoc
// @Summary      List WhatsApp Templates
// @Tags         Integrations
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/wa-templates [get]
func (h *CRMFinanceHandler) ListWATemplates(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, code, name, message_template FROM wa_templates WHERE is_active = TRUE`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID   int64  `json:"id"`
		Code string `json:"code"`
		Name string `json:"name"`
		Body string `json:"body_template"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Code, &it.Name, &it.Body) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListWebhooks godoc
// @Summary      List Webhooks
// @Tags         System
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/webhooks [get]
func (h *CRMFinanceHandler) ListWebhooks(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, url, is_active FROM webhook_endpoints ORDER BY id DESC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID       int64  `json:"id"`
		URL      string `json:"url"`
		IsActive bool   `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.URL, &it.IsActive) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// CreateDailyClosing executes end-of-day closing (Z-Report) for a store and date.
func (h *CRMFinanceHandler) CreateDailyClosing(c *fiber.Ctx) error {
	var body struct {
		StoreID     int64           `json:"store_id"`
		WarehouseID *int64          `json:"warehouse_id"`
		ClosingDate string          `json:"closing_date"`
		ActualCash  decimal.Decimal `json:"actual_cash"`
		Note        string          `json:"note"`
		Force       bool            `json:"force"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	if body.StoreID <= 0 {
		body.StoreID = 1
	}
	if body.ActualCash.IsNegative() {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "actual_cash tidak boleh negatif"})
	}
	closingDate := strings.TrimSpace(body.ClosingDate)
	if closingDate == "" {
		closingDate = time.Now().Format("2006-01-02")
	}

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	if !body.Force {
		var openCount int
		if err := tx.QueryRow(c.Context(), `
			SELECT COUNT(*) FROM shifts WHERE store_id = $1 AND status = 'open'
		`, body.StoreID).Scan(&openCount); err == nil && openCount > 0 {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"error": "masih ada shift kasir yang terbuka; tutup shift terlebih dahulu",
			})
		}
	}

	var (
		totalTx        int
		gross, disc    decimal.Decimal
		tax, net       decimal.Decimal
		cash, qris     decimal.Decimal
		debit, credit  decimal.Decimal
		ewallet, tempo decimal.Decimal
		completed      int
		cancelled      int
		refunded       int
	)
	err = tx.QueryRow(c.Context(), `
		SELECT
			COUNT(*),
			COALESCE(SUM(subtotal), 0),
			COALESCE(SUM(item_discount + order_discount), 0),
			COALESCE(SUM(tax_total), 0),
			COALESCE(SUM(CASE WHEN status = 'completed' THEN total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'completed' AND payment_type = 'cash' THEN total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'completed' AND payment_type = 'qris' THEN total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'completed' AND payment_type = 'debit' THEN total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'completed' AND payment_type = 'credit' THEN total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'completed' AND payment_type = 'ewallet' THEN total ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'completed' AND payment_status <> 'paid' THEN total - COALESCE(paid_amount, 0) ELSE 0 END), 0),
			COUNT(*) FILTER (WHERE status = 'completed'),
			COUNT(*) FILTER (WHERE status = 'cancelled'),
			COUNT(*) FILTER (WHERE status = 'refunded')
		FROM transactions
		WHERE store_id = $1 AND created_at::date = $2::date
	`, body.StoreID, closingDate).Scan(
		&totalTx, &gross, &disc, &tax, &net,
		&cash, &qris, &debit, &credit, &ewallet, &tempo,
		&completed, &cancelled, &refunded,
	)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	var openingCash, expectedCash decimal.Decimal
	_ = tx.QueryRow(c.Context(), `
		SELECT COALESCE(SUM(opening_cash), 0), COALESCE(SUM(opening_cash), 0) + $3
		FROM shifts
		WHERE store_id = $1 AND opening_time::date = $2::date
	`, body.StoreID, closingDate, cash).Scan(&openingCash, &expectedCash)

	diff := body.ActualCash.Sub(expectedCash)
	closingNo := fmt.Sprintf("CLS-%s-%d", strings.ReplaceAll(closingDate, "-", ""), time.Now().UnixNano()%100000)
	userID, _ := c.Locals("user_id").(int64)

	var id int64
	err = tx.QueryRow(c.Context(), `
		INSERT INTO daily_closings (
			closing_no, store_id, warehouse_id, closing_date,
			total_transactions, total_gross_sales, total_discount, total_tax, total_net_sales,
			total_cash, total_qris, total_debit, total_credit, total_ewallet, total_tempo,
			opening_cash, expected_cash, actual_cash, cash_difference,
			total_completed, total_cancelled, total_refunded,
			closed_by, note
		) VALUES (
			$1, $2, $3, $4::date,
			$5, $6, $7, $8, $9,
			$10, $11, $12, $13, $14, $15,
			$16, $17, $18, $19,
			$20, $21, $22,
			NULLIF($23, 0), $24
		)
		RETURNING id
	`, closingNo, body.StoreID, body.WarehouseID, closingDate,
		totalTx, gross, disc, tax, net,
		cash, qris, debit, credit, ewallet, tempo,
		openingCash, expectedCash, body.ActualCash, diff,
		completed, cancelled, refunded,
		userID, body.Note,
	).Scan(&id)
	if err != nil {
		return internalError(c, "gagal menyimpan daily closing (kemungkinan tanggal sudah ditutup)", err)
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"id":         id,
		"closing_no": closingNo,
		"net_sales":  net,
		"difference": diff,
	})
}

// CreateWebhook registers a new webhook endpoint URL.
func (h *CRMFinanceHandler) CreateWebhook(c *fiber.Ctx) error {
	var body struct {
		URL      string `json:"url"`
		IsActive *bool  `json:"is_active"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	rawURL := strings.TrimSpace(body.URL)
	parsed, err := url.ParseRequestURI(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "url webhook harus berupa http:// atau https:// yang valid"})
	}
	active := true
	if body.IsActive != nil {
		active = *body.IsActive
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO webhook_endpoints (url, is_active)
		VALUES ($1, $2)
		RETURNING id
	`, rawURL, active).Scan(&id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id, "url": rawURL, "is_active": active})
}

// DeleteWebhook deletes a webhook endpoint by ID.
func (h *CRMFinanceHandler) DeleteWebhook(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid webhook id"})
	}
	tag, err := h.pool.Exec(c.Context(), `DELETE FROM webhook_endpoints WHERE id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "webhook not found"})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

// CreateWATemplate creates a new WhatsApp message template.
func (h *CRMFinanceHandler) CreateWATemplate(c *fiber.Ctx) error {
	var body struct {
		Code            string `json:"code"`
		Name            string `json:"name"`
		Category        string `json:"category"`
		MessageTemplate string `json:"message_template"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	code := strings.TrimSpace(body.Code)
	name := strings.TrimSpace(body.Name)
	msg := strings.TrimSpace(body.MessageTemplate)
	cat := strings.ToLower(strings.TrimSpace(body.Category))
	if cat == "" {
		cat = "transaction"
	}
	if code == "" || name == "" || msg == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "code, name, dan message_template wajib diisi"})
	}
	switch cat {
	case "transaction", "reminder", "report", "marketing":
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "category tidak valid"})
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO wa_templates (code, name, category, message_template)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, code, name, cat, msg).Scan(&id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// UpdateWATemplate updates an existing WhatsApp message template.
func (h *CRMFinanceHandler) UpdateWATemplate(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid template id"})
	}
	var body struct {
		Name            string `json:"name"`
		MessageTemplate string `json:"message_template"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	tag, err := h.pool.Exec(c.Context(), `
		UPDATE wa_templates
		SET name = COALESCE(NULLIF($1, ''), name),
		    message_template = COALESCE(NULLIF($2, ''), message_template)
		WHERE id = $3
	`, strings.TrimSpace(body.Name), strings.TrimSpace(body.MessageTemplate), id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "template not found"})
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

// DeleteWATemplate deletes a WhatsApp template by ID.
func (h *CRMFinanceHandler) DeleteWATemplate(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid template id"})
	}
	tag, err := h.pool.Exec(c.Context(), `DELETE FROM wa_templates WHERE id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "template not found"})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

// GetCustomerPoints returns a customer's current loyalty point balance and tier.
func (h *CRMFinanceHandler) GetCustomerPoints(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid customer id"})
	}
	var points int
	var tier string
	if err := h.pool.QueryRow(c.Context(), `
		SELECT COALESCE(loyalty_points, 0), COALESCE(tier::text, 'bronze')
		FROM customers
		WHERE id = $1 AND is_active = TRUE
	`, id).Scan(&points, &tier); err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "customer not found"})
	}
	return c.JSON(fiber.Map{"customer_id": id, "loyalty_points": points, "tier": tier})
}

// RedeemCustomerPoints deducts loyalty points from a customer atomically.
func (h *CRMFinanceHandler) RedeemCustomerPoints(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid customer id"})
	}
	var body struct {
		Points int    `json:"points"`
		Reason string `json:"reason"`
	}
	if err := c.BodyParser(&body); err != nil || body.Points <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "points > 0 wajib diisi"})
	}
	var remaining int
	err = h.pool.QueryRow(c.Context(), `
		UPDATE customers
		SET loyalty_points = loyalty_points - $2, updated_at = NOW()
		WHERE id = $1 AND is_active = TRUE AND COALESCE(loyalty_points, 0) >= $2
		RETURNING loyalty_points
	`, id, body.Points).Scan(&remaining)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "customer tidak ditemukan atau poin tidak mencukupi"})
	}
	return c.JSON(fiber.Map{"customer_id": id, "redeemed": body.Points, "remaining_points": remaining})
}
