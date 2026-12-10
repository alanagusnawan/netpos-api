package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/netpos/kasir-api/internal/model"
	"github.com/shopspring/decimal"
)

type TransactionRepo struct {
	pool *pgxpool.Pool
}

func NewTransactionRepo(pool *pgxpool.Pool) *TransactionRepo {
	return &TransactionRepo{pool: pool}
}

func (r *TransactionRepo) Checkout(ctx context.Context, cashierID int64, req model.CheckoutRequest) (*model.Transaction, error) {
	if req.StoreID == 0 {
		req.StoreID = 1
	}
	if req.WarehouseID == 0 {
		req.WarehouseID = 1
	}
	if req.PaymentType == "" {
		req.PaymentType = "cash"
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var invoiceNo string
	if err := tx.QueryRow(ctx, `SELECT next_sequence('invoice')`).Scan(&invoiceNo); err != nil {
		return nil, fmt.Errorf("next_sequence: %w", err)
	}

	subtotal := decimal.Zero
	itemDiscountTotal := decimal.Zero
	type resolvedItem struct {
		productID int64
		name      string
		sku       string
		unitID    int64
		qty       int
		price     decimal.Decimal
		discount  decimal.Decimal
		subtotal  decimal.Decimal
		cost      decimal.Decimal
	}
	resolved := make([]resolvedItem, 0, len(req.Items))

	for _, it := range req.Items {
		if it.Qty <= 0 {
			return nil, fmt.Errorf("qty for product %d must be > 0", it.ProductID)
		}
		var pName, pSKU string
		var unitID int64
		var price, cost decimal.Decimal
		var trackStock bool

		err := tx.QueryRow(ctx, `
			SELECT name, sku, unit_id, price, cost, track_stock
			FROM products
			WHERE id = $1 AND deleted_at IS NULL
		`, it.ProductID).Scan(&pName, &pSKU, &unitID, &price, &cost, &trackStock)
		if err != nil {
			return nil, fmt.Errorf("product %d not found: %w", it.ProductID, err)
		}

		if it.UnitPrice != nil && !it.UnitPrice.IsNegative() {
			price = *it.UnitPrice
		}
		discount := decimal.Zero
		if it.Discount != nil && it.Discount.IsPositive() {
			discount = *it.Discount
		}

		if trackStock {
			var qtyAvail int
			err := tx.QueryRow(ctx, `
				SELECT stock FROM inventory
				WHERE product_id = $1 AND warehouse_id = $2
				FOR UPDATE
			`, it.ProductID, req.WarehouseID).Scan(&qtyAvail)
			var allowNegVal string
			allowNegative := false
			if err := r.pool.QueryRow(ctx, `
				SELECT value::text FROM settings
				WHERE LOWER(key) LIKE '%allow_negative_stock%'
				  AND LOWER(TRIM(BOTH '"' FROM TRIM(value::text))) IN ('true', '1', 'yes')
				LIMIT 1
			`).Scan(&allowNegVal); err == nil {
				allowNegative = true
			}
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					if !allowNegative {
						return nil, fmt.Errorf("insufficient stock for %s (avail=0, req=%d)", pName, it.Qty)
					}
					if _, insErr := tx.Exec(ctx, `
						INSERT INTO inventory (product_id, warehouse_id, stock)
						VALUES ($1, $2, $3)
					`, it.ProductID, req.WarehouseID, -it.Qty); insErr != nil {
						return nil, insErr
					}
				} else {
					return nil, fmt.Errorf("inventory not found for product %d: %w", it.ProductID, err)
				}
			} else {
				if !allowNegative && qtyAvail < it.Qty {
					return nil, fmt.Errorf("insufficient stock for %s (avail=%d, req=%d)", pName, qtyAvail, it.Qty)
				}
				if _, err := tx.Exec(ctx, `
					UPDATE inventory SET stock = stock - $1
					WHERE product_id = $2 AND warehouse_id = $3
				`, it.Qty, it.ProductID, req.WarehouseID); err != nil {
					return nil, err
				}
			}
		}

		grossLine := price.Mul(decimal.NewFromInt(int64(it.Qty)))
		if discount.GreaterThan(grossLine) {
			discount = grossLine
		}
		lineTotal := grossLine.Sub(discount)
		subtotal = subtotal.Add(grossLine)
		itemDiscountTotal = itemDiscountTotal.Add(discount)
		resolved = append(resolved, resolvedItem{
			productID: it.ProductID,
			name:      pName,
			sku:       pSKU,
			unitID:    unitID,
			qty:       it.Qty,
			price:     price,
			discount:  discount,
			subtotal:  lineTotal,
			cost:      cost,
		})
	}

	total := subtotal.Sub(itemDiscountTotal)
	change := req.PaidAmount.Sub(total)
	if change.IsNegative() {
		change = decimal.Zero
	}
	txPayType := "cash"
	if req.PaymentType == "tempo" {
		txPayType = "tempo"
	}
	payStatus := "paid"
	if req.PaidAmount.LessThan(total) {
		if txPayType == "tempo" {
			payStatus = "unpaid"
		} else {
			return nil, fmt.Errorf("paid amount %s less than total %s", req.PaidAmount, total)
		}
	}

	var out model.Transaction
	err = tx.QueryRow(ctx, `
		INSERT INTO transactions (
			invoice_no, store_id, warehouse_id, cashier_id, shift_id, customer_id,
			subtotal, item_discount, total, paid_amount, change_amount, payment_status, status, payment_type, note
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::payment_status, 'completed'::transaction_status, $13, $14)
		RETURNING id, invoice_no, store_id, warehouse_id, cashier_id, customer_id,
		          subtotal, total, paid_amount, change_amount, payment_status::text, status::text, payment_type, created_at
	`, invoiceNo, req.StoreID, req.WarehouseID, cashierID, req.ShiftID, req.CustomerID,
		subtotal, itemDiscountTotal, total, req.PaidAmount, change, payStatus, txPayType, req.Note,
	).Scan(
		&out.ID, &out.InvoiceNo, &out.StoreID, &out.WarehouseID, &out.CashierID, &out.CustomerID,
		&out.Subtotal, &out.Total, &out.PaidAmount, &out.ChangeAmount, &out.PaymentStatus, &out.Status, &out.PaymentType, &out.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("insert transaction: %w", err)
	}

	for _, r := range resolved {
		if _, err := tx.Exec(ctx, `
			INSERT INTO transaction_items (
				transaction_id, product_id, source_warehouse_id, product_name, sku, unit_id, qty, unit_price, unit_cost, discount_per_item, subtotal
			) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		`, out.ID, r.productID, req.WarehouseID, r.name, r.sku, r.unitID, r.qty, r.price, r.cost, r.discount, r.subtotal); err != nil {
			return nil, fmt.Errorf("insert transaction_item: %w", err)
		}
	}

	if req.PaidAmount.IsPositive() {
		payMethod := req.PaymentType
		if payMethod == "" || payMethod == "tempo" {
			payMethod = "cash"
		}
		if payMethod == "gift_card" && req.GiftCardCode != "" {
			tag, err := tx.Exec(ctx, `
				UPDATE gift_cards
				SET balance = balance - $1
				WHERE code = $2 AND is_active = TRUE AND balance >= $1
			`, total, req.GiftCardCode)
			if err != nil {
				return nil, fmt.Errorf("update gift card: %w", err)
			}
			if tag.RowsAffected() == 0 {
				return nil, fmt.Errorf("gift card %s tidak valid atau saldo tidak cukup", req.GiftCardCode)
			}
		}
		_, _ = tx.Exec(ctx, `
			INSERT INTO payments (transaction_id, method, amount, reference_no)
			VALUES ($1, $2::payment_method, $3, NULLIF($4, ''))
		`, out.ID, payMethod, req.PaidAmount, req.GiftCardCode)
	}

	if req.HeldID != nil && *req.HeldID > 0 {
		_, _ = tx.Exec(ctx, `
			UPDATE held_transactions
			SET status = 'resumed', resumed_transaction_id = $1
			WHERE id = $2 AND status = 'held'
		`, out.ID, *req.HeldID)
	}

	if req.ShiftID != nil && *req.ShiftID > 0 {
		if _, err := tx.Exec(ctx, `
			UPDATE shifts
			SET total_sales = COALESCE(total_sales, 0) + $1,
			    total_transactions = COALESCE(total_transactions, 0) + 1
			WHERE id = $2
		`, total, *req.ShiftID); err != nil {
			return nil, fmt.Errorf("update shift: %w", err)
		}
	}

	if req.PaymentType == "tempo" && req.CustomerID != nil && *req.CustomerID > 0 {
		debtAdd := total.Sub(req.PaidAmount)
		if debtAdd.IsPositive() {
			if _, err := tx.Exec(ctx, `
				UPDATE customers SET current_debt = COALESCE(current_debt, 0) + $1 WHERE id = $2
			`, debtAdd, *req.CustomerID); err != nil {
				return nil, fmt.Errorf("update customer debt: %w", err)
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return &out, nil
}

func (r *TransactionRepo) List(ctx context.Context, limit, offset int, startDate, endDate string) ([]model.Transaction, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, invoice_no, store_id, warehouse_id, cashier_id, customer_id,
		       subtotal, total, paid_amount, change_amount, payment_status::text, status::text, payment_type, created_at
		FROM transactions
		WHERE ($3 = '' OR (created_at AT TIME ZONE 'Asia/Jakarta')::date >= $3::date)
		  AND ($4 = '' OR (created_at AT TIME ZONE 'Asia/Jakarta')::date <= $4::date)
		ORDER BY id DESC
		LIMIT $1 OFFSET $2
	`, limit, offset, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []model.Transaction
	for rows.Next() {
		var t model.Transaction
		if err := rows.Scan(
			&t.ID, &t.InvoiceNo, &t.StoreID, &t.WarehouseID, &t.CashierID, &t.CustomerID,
			&t.Subtotal, &t.Total, &t.PaidAmount, &t.ChangeAmount, &t.PaymentStatus, &t.Status, &t.PaymentType, &t.CreatedAt,
		); err != nil {
			return nil, err
		}
		items = append(items, t)
	}
	return items, rows.Err()
}

// GetByID mengambil detail transaksi beserta item-itemnya.
// Bila transaksi tidak ditemukan, error dari pgx.NoRows dikembalikan apa adanya.
func (r *TransactionRepo) GetByID(ctx context.Context, id int64) (*model.TransactionDetail, error) {
	var d model.TransactionDetail
	err := r.pool.QueryRow(ctx, `
		SELECT id, invoice_no, store_id, warehouse_id, cashier_id, customer_id,
		       subtotal, total, paid_amount, change_amount, payment_status::text, status::text, payment_type, created_at
		FROM transactions
		WHERE id = $1
	`, id).Scan(
		&d.ID, &d.InvoiceNo, &d.StoreID, &d.WarehouseID, &d.CashierID, &d.CustomerID,
		&d.Subtotal, &d.Total, &d.PaidAmount, &d.ChangeAmount, &d.PaymentStatus, &d.Status,
		&d.PaymentType, &d.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	rows, err := r.pool.Query(ctx, `
		SELECT id, product_id, product_name, sku, qty, COALESCE(unit_code, ''),
		       unit_price, COALESCE(discount_per_item, 0), subtotal
		FROM transaction_items
		WHERE transaction_id = $1
		ORDER BY id
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	d.Items = make([]model.TransactionItem, 0)
	for rows.Next() {
		var item model.TransactionItem
		if err := rows.Scan(
			&item.ID, &item.ProductID, &item.ProductName, &item.SKU, &item.Qty,
			&item.UnitCode, &item.UnitPrice, &item.Discount, &item.Subtotal,
		); err != nil {
			return nil, err
		}
		d.Items = append(d.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return &d, nil
}

func (r *TransactionRepo) Void(ctx context.Context, txID, userID int64, reason string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var status, payType string
	var warehouseID int64
	var shiftID, customerID *int64
	var total, paidAmount decimal.Decimal
	err = tx.QueryRow(ctx, `
		SELECT status::text, warehouse_id, shift_id, customer_id, payment_type, total, COALESCE(paid_amount, 0)
		FROM transactions
		WHERE id = $1
		FOR UPDATE
	`, txID).Scan(&status, &warehouseID, &shiftID, &customerID, &payType, &total, &paidAmount)
	if err != nil {
		return fmt.Errorf("transaction not found: %w", err)
	}
	if status == "cancelled" {
		return fmt.Errorf("transaction already cancelled")
	}

	rows, err := tx.Query(ctx, `
		SELECT product_id, qty
		FROM transaction_items
		WHERE transaction_id = $1 AND product_id IS NOT NULL
	`, txID)
	if err != nil {
		return err
	}
	type itemQty struct {
		productID int64
		qty       int
	}
	var items []itemQty
	for rows.Next() {
		var it itemQty
		if err := rows.Scan(&it.productID, &it.qty); err != nil {
			rows.Close()
			return err
		}
		items = append(items, it)
	}
	rows.Close()

	for _, it := range items {
		if _, err := tx.Exec(ctx, `
			UPDATE inventory SET stock = stock + $1, updated_at = NOW()
			WHERE product_id = $2 AND warehouse_id = $3 AND variant_id IS NULL
		`, it.qty, it.productID, warehouseID); err != nil {
			return err
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE transactions
		SET status = 'cancelled'::transaction_status,
		    note = COALESCE(note || ' | ', '') || 'VOID: ' || $2
		WHERE id = $1
	`, txID, reason); err != nil {
		return err
	}

	if shiftID != nil && *shiftID > 0 {
		_, _ = tx.Exec(ctx, `
			UPDATE shifts
			SET total_sales = GREATEST(0, COALESCE(total_sales, 0) - $1),
			    total_transactions = GREATEST(0, COALESCE(total_transactions, 0) - 1)
			WHERE id = $2
		`, total, *shiftID)
	}

	if payType == "tempo" && customerID != nil && *customerID > 0 {
		debtSub := total.Sub(paidAmount)
		if debtSub.IsPositive() {
			_, _ = tx.Exec(ctx, `
				UPDATE customers SET current_debt = GREATEST(0, COALESCE(current_debt, 0) - $1) WHERE id = $2
			`, debtSub, *customerID)
		}
	}

	return tx.Commit(ctx)
}
