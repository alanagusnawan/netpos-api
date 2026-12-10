package handler

import (
	"strconv"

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
		WHERE id = $4 AND deleted_at IS NULL
	`, body.Name, body.Phone, body.Email, id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	_, err := h.pool.Exec(c.Context(), `UPDATE customers SET deleted_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	rows, err := h.pool.Query(c.Context(), `SELECT id, label, address_line, COALESCE(city,''), is_default FROM customer_addresses WHERE customer_id = $1`, id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"message": "deleted"})
}

func (h *CRMFinanceHandler) RecordBankBalance(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(400).JSON(fiber.Map{"error": "invalid id"})
	}
	var body struct {
		Balance     decimal.Decimal `json:"balance"`
		BalanceDate string          `json:"balance_date"`
		Note        string          `json:"note"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	_, err = h.pool.Exec(c.Context(), `
		INSERT INTO bank_daily_balances (bank_account_id, balance_date, balance, note)
		VALUES ($1, COALESCE(NULLIF($2, '')::date, (now() AT TIME ZONE 'Asia/Jakarta')::date), $3, $4)
		ON CONFLICT (bank_account_id, balance_date)
		DO UPDATE SET balance = EXCLUDED.balance, note = EXCLUDED.note, updated_at = now()
	`, id, body.BalanceDate, body.Balance, body.Note)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer tx.Rollback(c.Context())

	_, err = tx.Exec(c.Context(), `
		INSERT INTO bank_transfers (from_account_id, to_account_id, amount, transfer_date, note)
		VALUES ($1, $2, $3, (now() AT TIME ZONE 'Asia/Jakarta')::date, $4)
	`, body.FromAccountID, body.ToAccountID, body.Amount, body.Note)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	if err := adjust(body.ToAccountID, body.Amount); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	if err := tx.Commit(c.Context()); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
