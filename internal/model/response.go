package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type ErrorResponse struct {
	Error string `json:"error" example:"invalid request"`
}

type IDResponse struct {
	ID int64 `json:"id" example:"1"`
}

type StatusResponse struct {
	Status string `json:"status" example:"ok"`
}

type HealthResponse struct {
	Status string `json:"status" example:"ok"`
	DB     string `json:"db" example:"connected"`
}

type HealthErrorResponse struct {
	Status string `json:"status" example:"unhealthy"`
	DB     string `json:"db" example:"connection refused"`
}

type ShiftCloseResponse struct {
	Status  string `json:"status" example:"closed"`
	ShiftID int64  `json:"shift_id" example:"1"`
}

type VoidResponse struct {
	Status        string `json:"status" example:"voided"`
	TransactionID int64  `json:"transaction_id" example:"2"`
}

type VoidRequest struct {
	Reason string `json:"reason" example:"salah input"`
}

type COAItem struct {
	ID            int64  `json:"id" example:"1"`
	Code          string `json:"code" example:"1000"`
	Name          string `json:"name" example:"Kas"`
	Type          string `json:"type" example:"asset"`
	NormalBalance string `json:"normal_balance" example:"debit"`
	IsActive      bool   `json:"is_active" example:"true"`
}

type JournalItem struct {
	ID          int64           `json:"id" example:"1"`
	EntryNo     string          `json:"entry_no" example:"JU-20261201-000001"`
	EntryDate   time.Time       `json:"entry_date"`
	Description string          `json:"description" example:"Penjualan tunai"`
	TotalDebit  decimal.Decimal `json:"total_debit" example:"30000"`
	TotalCredit decimal.Decimal `json:"total_credit" example:"30000"`
	Status      string          `json:"status" example:"posted"`
	CreatedAt   time.Time       `json:"created_at"`
}

type DailySalesResponse struct {
	Date              string          `json:"date" example:"2026-12-01"`
	TotalTransactions int             `json:"total_transactions" example:"1"`
	TotalSales        decimal.Decimal `json:"total_sales" example:"30000"`
}

type ProductListResponse struct {
	Data []Product `json:"data"`
}

type ProductResponse struct {
	Data Product `json:"data"`
}

type WarehouseListResponse struct {
	Data []Warehouse `json:"data"`
}

type InventoryListResponse struct {
	Data []InventoryItem `json:"data"`
}

type CustomerListResponse struct {
	Data []Customer `json:"data"`
}

type ShiftResponse struct {
	Data Shift `json:"data"`
}

type TransactionListResponse struct {
	Data []Transaction `json:"data"`
}

type TransactionResponse struct {
	Data Transaction `json:"data"`
}

type COAListResponse struct {
	Data []COAItem `json:"data"`
}

type JournalListResponse struct {
	Data []JournalItem `json:"data"`
}
