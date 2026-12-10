package model

import (
	"time"

	"github.com/shopspring/decimal"
)

type CheckoutItem struct {
	ProductID int64            `json:"product_id"`
	Qty       int              `json:"qty"`
	UnitPrice *decimal.Decimal `json:"unit_price,omitempty"`
	Discount  *decimal.Decimal `json:"discount,omitempty"`
}

type CheckoutRequest struct {
	StoreID      int64           `json:"store_id"`
	WarehouseID  int64           `json:"warehouse_id"`
	ShiftID      *int64          `json:"shift_id"`
	CustomerID   *int64          `json:"customer_id"`
	HeldID       *int64          `json:"held_id,omitempty"`
	PaymentType  string          `json:"payment_type"` // cash | qris | debit | gift_card | tempo
	GiftCardCode string          `json:"gift_card_code,omitempty"`
	PaidAmount   decimal.Decimal `json:"paid_amount"`
	Note         string          `json:"note"`
	Items        []CheckoutItem  `json:"items"`
}

type Transaction struct {
	ID            int64           `json:"id"`
	InvoiceNo     string          `json:"invoice_no"`
	StoreID       int64           `json:"store_id"`
	WarehouseID   int64           `json:"warehouse_id"`
	CashierID     int64           `json:"cashier_id"`
	CustomerID    *int64          `json:"customer_id,omitempty"`
	Subtotal      decimal.Decimal `json:"subtotal"`
	Total         decimal.Decimal `json:"total"`
	PaidAmount    decimal.Decimal `json:"paid_amount"`
	ChangeAmount  decimal.Decimal `json:"change_amount"`
	PaymentStatus string          `json:"payment_status"`
	Status        string          `json:"status"`
	PaymentType   string          `json:"payment_type"`
	CreatedAt     time.Time       `json:"created_at"`
}

// TransactionItem adalah baris item pada detail transaksi.
type TransactionItem struct {
	ID          int64           `json:"id"`
	ProductID   *int64          `json:"product_id,omitempty"`
	ProductName string          `json:"product_name"`
	SKU         string          `json:"sku"`
	Qty         int             `json:"qty"`
	UnitCode    string          `json:"unit_code,omitempty"`
	UnitPrice   decimal.Decimal `json:"unit_price"`
	Discount    decimal.Decimal `json:"discount"`
	Subtotal    decimal.Decimal `json:"subtotal"`
}

// TransactionDetail menggabungkan header transaksi dengan item-itemnya.
type TransactionDetail struct {
	Transaction
	Items []TransactionItem `json:"items"`
}
