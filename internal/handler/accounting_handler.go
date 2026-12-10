package handler

import (
	"strconv"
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
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
	limit, _ := strconv.Atoi(c.Query("limit", "20"))
	offset, _ := strconv.Atoi(c.Query("offset", "0"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	rows, err := h.pool.Query(c.Context(), `
		SELECT id, entry_no, entry_date, COALESCE(description, ''), total_debit, total_credit, CASE WHEN is_posted THEN 'posted' ELSE 'draft' END, created_at
		FROM journal_entries
		ORDER BY id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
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
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
		}
		items = append(items, r)
	}
	return c.JSON(fiber.Map{"data": items})
}
