package model

import "github.com/shopspring/decimal"

type Product struct {
	ID         int64           `json:"id"`
	SKU        string          `json:"sku"`
	Name       string          `json:"name"`
	ShortName  *string         `json:"short_name,omitempty"`
	CategoryID *int64          `json:"category_id,omitempty"`
	BrandID    *int64          `json:"brand_id,omitempty"`
	UnitID     int64           `json:"unit_id"`
	Price      decimal.Decimal `json:"price"`
	Cost       decimal.Decimal `json:"cost"`
	Stock      int             `json:"stock"`
	IsActive   bool            `json:"is_active"`
	Barcodes   []string        `json:"barcodes,omitempty"`
	ImageURL   *string         `json:"image_url,omitempty"`
}

type CreateProductRequest struct {
	SKU          string          `json:"sku"`
	Name         string          `json:"name"`
	ShortName    *string         `json:"short_name"`
	CategoryID   *int64          `json:"category_id"`
	BrandID      *int64          `json:"brand_id"`
	UnitID       int64           `json:"unit_id"`
	Price        decimal.Decimal `json:"price"`
	Cost         decimal.Decimal `json:"cost"`
	Barcodes     []string        `json:"barcodes,omitempty"`
	ImageURL     *string         `json:"image_url,omitempty"`
	InitialStock int             `json:"initial_stock,omitempty"`
	WarehouseID  int64           `json:"warehouse_id,omitempty"`
}
