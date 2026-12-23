package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type Shift struct {
	ID                int64            `json:"id"`
	CashierID         int64            `json:"cashier_id"`
	StoreID           int64            `json:"store_id"`
	WarehouseID       int64            `json:"warehouse_id"`
	OpeningTime       time.Time        `json:"opening_time"`
	ClosingTime       *time.Time       `json:"closing_time,omitempty"`
	OpeningCash       decimal.Decimal  `json:"opening_cash"`
	ActualCash        *decimal.Decimal `json:"actual_cash,omitempty"`
	TotalSales        decimal.Decimal  `json:"total_sales"`
	TotalTransactions int              `json:"total_transactions"`
	Status            string           `json:"status"`
}

type OpenShiftRequest struct {
	StoreID     int64           `json:"store_id"`
	WarehouseID int64           `json:"warehouse_id"`
	OpeningCash decimal.Decimal `json:"opening_cash"`
	Note        string          `json:"note"`
}

type CloseShiftRequest struct {
	ActualCash decimal.Decimal `json:"actual_cash"`
	Note       string          `json:"note"`
}
