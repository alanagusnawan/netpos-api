package model

import "github.com/shopspring/decimal"

type Customer struct {
	ID          int64           `json:"id"`
	Code        string          `json:"code"`
	Name        string          `json:"name"`
	Phone       *string         `json:"phone,omitempty"`
	Email       *string         `json:"email,omitempty"`
	CreditLimit decimal.Decimal `json:"credit_limit"`
	CurrentDebt decimal.Decimal `json:"current_debt"`
	Points      int             `json:"points"`
	IsActive    bool            `json:"is_active"`
}

type CreateCustomerRequest struct {
	Code        string          `json:"code"`
	Name        string          `json:"name"`
	Phone       *string         `json:"phone"`
	Email       *string         `json:"email"`
	CreditLimit decimal.Decimal `json:"credit_limit"`
}
