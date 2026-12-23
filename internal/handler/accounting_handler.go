package handler

import (
	"encoding/csv"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
)

type AccountingHandler struct {
	pool *pgxpool.Pool
}

func NewAccountingHandler(pool *pgxpool.Pool) *AccountingHandler {
	return &AccountingHandler{pool: pool}
}

// ListCOA godoc
// @Summary      List Chart of Accounts
// @Description  Menampilkan daftar akun akuntansi aktif
// @Tags         Accounting
// @Produce      json
// @Success      200  {object}  model.COAListResponse
// @Failure      401  {object}  model.ErrorResponse
// @Failure      403  {object}  model.ErrorResponse
// @Failure      500  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/accounting/coa [get]
func (h *AccountingHandler) ListCOA(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT id, account_code, account_name, account_type, normal_balance, is_active
		FROM chart_of_accounts
		WHERE is_active = TRUE
		ORDER BY account_code
	`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type coa struct {
		ID            int64  `json:"id"`
		Code          string `json:"code"`
		Name          string `json:"name"`
		Type          string `json:"type"`
		NormalBalance string `json:"normal_balance"`
		IsActive      bool   `json:"is_active"`
	}
	var items []coa
	for rows.Next() {
		var item coa
		if err := rows.Scan(&item.ID, &item.Code, &item.Name, &item.Type, &item.NormalBalance, &item.IsActive); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		items = append(items, item)
	}
	return c.JSON(fiber.Map{"data": items})
}

// ListJournals godoc
// @Summary      List Journal Entries
// @Description  Menampilkan daftar jurnal akuntansi dengan pagination
// @Tags         Accounting
// @Produce      json
// @Param        limit   query     int  false  "Jumlah data per halaman (default 20, max 100)"
// @Param        offset  query     int  false  "Offset data (default 0)"
// @Success      200     {object}  model.JournalListResponse
// @Failure      401     {object}  model.ErrorResponse
// @Failure      403     {object}  model.ErrorResponse
// @Failure      500     {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/accounting/journals [get]
func (h *AccountingHandler) ListJournals(c *fiber.Ctx) error {
	limit, offset := parsePagination(c, 20, 100)

	rows, err := h.pool.Query(c.Context(), `
		SELECT id, entry_no, entry_date, COALESCE(description, ''), total_debit, total_credit, CASE WHEN is_posted THEN 'posted' ELSE 'draft' END, created_at
		FROM journal_entries
		ORDER BY id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type journal struct {
		ID          int64           `json:"id"`
		EntryNo     string          `json:"entry_no"`
		EntryDate   time.Time       `json:"entry_date"`
		Description string          `json:"description"`
		TotalDebit  decimal.Decimal `json:"total_debit"`
		TotalCredit decimal.Decimal `json:"total_credit"`
		Status      string          `json:"status"`
		CreatedAt   time.Time       `json:"created_at"`
	}
	var items []journal
	for rows.Next() {
		var j journal
		if err := rows.Scan(&j.ID, &j.EntryNo, &j.EntryDate, &j.Description, &j.TotalDebit, &j.TotalCredit, &j.Status, &j.CreatedAt); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		items = append(items, j)
	}
	return c.JSON(fiber.Map{"data": items})
}

// DailySalesReport godoc
// @Summary      Daily Sales Report
// @Description  Ringkasan jumlah transaksi dan total penjualan harian
// @Tags         Reports
// @Produce      json
// @Param        date  query     string  false  "Tanggal (YYYY-MM-DD, default hari ini)"
// @Success      200   {object}  model.DailySalesResponse
// @Failure      401   {object}  model.ErrorResponse
// @Failure      403   {object}  model.ErrorResponse
// @Failure      500   {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/reports/daily-sales [get]
func (h *AccountingHandler) DailySalesReport(c *fiber.Ctx) error {
	date := c.Query("date", time.Now().Format("2006-01-02"))
	var count int
	var totalSales decimal.Decimal
	err := h.pool.QueryRow(c.Context(), `
		SELECT COUNT(*), COALESCE(SUM(total), 0)
		FROM transactions
		WHERE DATE(created_at) = $1::date AND status = 'completed'
	`, date).Scan(&count, &totalSales)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{
		"date":               date,
		"total_transactions": count,
		"total_sales":        totalSales,
	})
}

// TrialBalance godoc
// @Summary      Trial Balance Report
// @Description  Laporan neraca saldo per akun dari jurnal yang sudah diposting
// @Tags         Reports
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Failure      500  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/reports/trial-balance [get]
func (h *AccountingHandler) TrialBalance(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT coa.account_code, coa.account_name, coa.account_type,
		       COALESCE(SUM(jl.debit), 0) AS total_debit,
		       COALESCE(SUM(jl.credit), 0) AS total_credit
		FROM chart_of_accounts coa
		LEFT JOIN journal_lines jl ON jl.account_id = coa.id
		WHERE coa.is_active = TRUE
		GROUP BY coa.id, coa.account_code, coa.account_name, coa.account_type
		ORDER BY coa.account_code
	`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type row struct {
		Code   string          `json:"code"`
		Name   string          `json:"name"`
		Type   string          `json:"type"`
		Debit  decimal.Decimal `json:"debit"`
		Credit decimal.Decimal `json:"credit"`
	}
	var items []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.Code, &r.Name, &r.Type, &r.Debit, &r.Credit); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		items = append(items, r)
	}
	return c.JSON(fiber.Map{"data": items})
}

// ListFiscalPeriods lists monthly fiscal periods.
func (h *AccountingHandler) ListFiscalPeriods(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT id, period_year, period_month, start_date::text, end_date::text, status, COALESCE(note, '')
		FROM fiscal_periods
		ORDER BY period_year DESC, period_month DESC
		LIMIT 24
	`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	type item struct {
		ID          int64  `json:"id"`
		PeriodYear  int    `json:"period_year"`
		PeriodMonth int    `json:"period_month"`
		StartDate   string `json:"start_date"`
		EndDate     string `json:"end_date"`
		Status      string `json:"status"`
		Note        string `json:"note"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.PeriodYear, &it.PeriodMonth, &it.StartDate, &it.EndDate, &it.Status, &it.Note) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// CloseFiscalPeriod locks an open fiscal period.
func (h *AccountingHandler) CloseFiscalPeriod(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid fiscal period id"})
	}
	var body struct {
		Note string `json:"note"`
	}
	_ = c.BodyParser(&body)
	userID, _ := c.Locals("user_id").(int64)

	tag, err := h.pool.Exec(c.Context(), `
		UPDATE fiscal_periods
		SET status = 'closed',
		    closed_at = NOW(),
		    closed_by = NULLIF($2, 0),
		    note = COALESCE(NULLIF($3, ''), note)
		WHERE id = $1 AND status = 'open'
	`, id, userID, strings.TrimSpace(body.Note))
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if tag.RowsAffected() == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "fiscal period tidak ditemukan atau sudah ditutup"})
	}
	return c.JSON(fiber.Map{"status": "closed"})
}

// ExportDailySalesCSV exports daily sales summary as CSV.
func (h *AccountingHandler) ExportDailySalesCSV(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT created_at::date::text AS sale_date,
		       COUNT(*)::text AS total_tx,
		       COALESCE(SUM(total), 0)::text AS total_sales
		FROM transactions
		WHERE status = 'completed'
		GROUP BY created_at::date
		ORDER BY sale_date DESC
		LIMIT 90
	`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()

	var sb strings.Builder
	w := csv.NewWriter(&sb)
	_ = w.Write([]string{"sale_date", "total_transactions", "total_sales"})
	for rows.Next() {
		var d, cnt, tot string
		if rows.Scan(&d, &cnt, &tot) == nil {
			_ = w.Write([]string{d, cnt, tot})
		}
	}
	w.Flush()

	filename := "daily_sales_" + time.Now().Format("20060102") + ".csv"
	c.Set("Content-Type", "text/csv; charset=utf-8")
	c.Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	return c.SendString(sb.String())
}

// CreateCOA adds a new Chart of Accounts entry.
func (h *AccountingHandler) CreateCOA(c *fiber.Ctx) error {
	var body struct {
		AccountCode   string `json:"account_code"`
		AccountName   string `json:"account_name"`
		AccountType   string `json:"account_type"`
		NormalBalance string `json:"normal_balance"`
		Description   string `json:"description"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	code := strings.TrimSpace(body.AccountCode)
	name := strings.TrimSpace(body.AccountName)
	accType := strings.ToLower(strings.TrimSpace(body.AccountType))
	norm := strings.ToLower(strings.TrimSpace(body.NormalBalance))
	if code == "" || name == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "account_code dan account_name wajib diisi"})
	}
	switch accType {
	case "asset", "liability", "equity", "revenue", "expense":
	default:
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "account_type tidak valid"})
	}
	if norm != "debit" && norm != "credit" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "normal_balance harus debit atau credit"})
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO chart_of_accounts (account_code, account_name, account_type, normal_balance, description, is_active)
		VALUES ($1, $2, $3, $4, $5, TRUE)
		RETURNING id
	`, code, name, accType, norm, strings.TrimSpace(body.Description)).Scan(&id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id})
}

// CreateJournal creates and posts a balanced manual journal entry (total debit == total credit).
func (h *AccountingHandler) CreateJournal(c *fiber.Ctx) error {
	var body struct {
		EntryDate   string `json:"entry_date"`
		Description string `json:"description"`
		Lines       []struct {
			AccountID   int64           `json:"account_id"`
			Debit       decimal.Decimal `json:"debit"`
			Credit      decimal.Decimal `json:"credit"`
			Description string          `json:"description"`
		} `json:"lines"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}
	if len(body.Lines) < 2 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "jurnal minimal memiliki 2 baris (debit & credit)"})
	}
	entryDate := strings.TrimSpace(body.EntryDate)
	if entryDate == "" {
		entryDate = time.Now().Format("2006-01-02")
	}

	totalDebit := decimal.Zero
	totalCredit := decimal.Zero
	for _, l := range body.Lines {
		if l.AccountID <= 0 || l.Debit.IsNegative() || l.Credit.IsNegative() {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "setiap baris harus memiliki account_id > 0 dan debit/credit >= 0"})
		}
		totalDebit = totalDebit.Add(l.Debit)
		totalCredit = totalCredit.Add(l.Credit)
	}
	if !totalDebit.IsPositive() || !totalDebit.Equal(totalCredit) {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "total debit harus sama dengan total credit dan > 0"})
	}

	tx, err := h.pool.Begin(c.Context())
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer tx.Rollback(c.Context())

	var closedCount int
	if err := tx.QueryRow(c.Context(), `
		SELECT COUNT(*) FROM fiscal_periods
		WHERE status = 'closed' AND $1::date BETWEEN start_date AND end_date
	`, entryDate).Scan(&closedCount); err == nil && closedCount > 0 {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "periode fiskal untuk tanggal ini sudah ditutup"})
	}

	userID, _ := c.Locals("user_id").(int64)
	entryNo := "JRN-" + strings.ReplaceAll(entryDate, "-", "") + "-" + strconv.FormatInt(time.Now().UnixNano()%100000, 10)

	var entryID int64
	if err := tx.QueryRow(c.Context(), `
		INSERT INTO journal_entries (entry_no, entry_date, description, reference_type, total_debit, total_credit, is_posted, created_by)
		VALUES ($1, $2::date, $3, 'adjustment', $4, $5, TRUE, NULLIF($6, 0))
		RETURNING id
	`, entryNo, entryDate, strings.TrimSpace(body.Description), totalDebit, totalCredit, userID).Scan(&entryID); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}

	for _, l := range body.Lines {
		if _, err := tx.Exec(c.Context(), `
			INSERT INTO journal_lines (entry_id, account_id, debit, credit, description)
			VALUES ($1, $2, $3, $4, $5)
		`, entryID, l.AccountID, l.Debit, l.Credit, strings.TrimSpace(l.Description)); err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
	}

	if err := tx.Commit(c.Context()); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": entryID, "entry_no": entryNo})
}

// ARAPAgingReport returns total outstanding Accounts Receivable (AR) and Accounts Payable (AP).
func (h *AccountingHandler) ARAPAgingReport(c *fiber.Ctx) error {
	var arTotal, apTotal decimal.Decimal
	if err := h.pool.QueryRow(c.Context(), `
		SELECT COALESCE(SUM(total - COALESCE(paid_amount, 0)), 0)
		FROM transactions
		WHERE status = 'completed' AND payment_status <> 'paid'::payment_status
	`).Scan(&arTotal); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	if err := h.pool.QueryRow(c.Context(), `
		SELECT COALESCE(SUM(GREATEST(0, po.total - COALESCE(paid.amt, 0))), 0)
		FROM purchase_orders po
		LEFT JOIN (
			SELECT po_id, SUM(amount) AS amt
			FROM supplier_payment_allocations
			GROUP BY po_id
		) paid ON paid.po_id = po.id
		WHERE po.status <> 'cancelled'
	`).Scan(&apTotal); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{
		"accounts_receivable_outstanding": arTotal,
		"accounts_payable_outstanding":    apTotal,
	})
}
