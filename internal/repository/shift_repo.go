package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/netpos/kasir-api/internal/model"
	"github.com/shopspring/decimal"
)

var (
	ErrShiftAlreadyOpen = errors.New("kasir masih memiliki shift yang terbuka")
	ErrShiftNotOpen     = errors.New("shift tidak ditemukan atau sudah ditutup")
	ErrNegativeCash     = errors.New("nominal kas tidak boleh negatif")
)

type ShiftRepo struct {
	pool *pgxpool.Pool
}

func NewShiftRepo(pool *pgxpool.Pool) *ShiftRepo {
	return &ShiftRepo{pool: pool}
}

func (r *ShiftRepo) GetCurrent(ctx context.Context, cashierID int64) (*model.Shift, error) {
	var s model.Shift
	err := r.pool.QueryRow(ctx, `
		SELECT id, cashier_id, store_id, warehouse_id, opening_time, closing_time,
		       opening_cash, actual_cash, COALESCE(total_sales, 0), COALESCE(total_transactions, 0), status::text
		FROM shifts
		WHERE cashier_id = $1 AND status = 'open'
		ORDER BY opening_time DESC
		LIMIT 1
	`, cashierID).Scan(
		&s.ID, &s.CashierID, &s.StoreID, &s.WarehouseID, &s.OpeningTime, &s.ClosingTime,
		&s.OpeningCash, &s.ActualCash, &s.TotalSales, &s.TotalTransactions, &s.Status,
	)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *ShiftRepo) Open(ctx context.Context, cashierID int64, req model.OpenShiftRequest) (int64, error) {
	if req.OpeningCash.IsNegative() {
		return 0, ErrNegativeCash
	}
	if req.StoreID == 0 {
		req.StoreID = 1
	}
	if req.WarehouseID == 0 {
		req.WarehouseID = 1
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)

	var existingID int64
	if err := tx.QueryRow(ctx, `
		SELECT id FROM shifts WHERE cashier_id = $1 AND status = 'open' LIMIT 1
	`, cashierID).Scan(&existingID); err == nil {
		return 0, ErrShiftAlreadyOpen
	}

	var id int64
	err = tx.QueryRow(ctx, `
		INSERT INTO shifts (cashier_id, store_id, warehouse_id, opening_cash, note)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, cashierID, req.StoreID, req.WarehouseID, req.OpeningCash, req.Note).Scan(&id)
	if err != nil {
		return 0, err
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return id, nil
}

func (r *ShiftRepo) Close(ctx context.Context, shiftID int64, req model.CloseShiftRequest) error {
	if req.ActualCash.IsNegative() {
		return ErrNegativeCash
	}
	tag, err := r.pool.Exec(ctx, `
		UPDATE shifts
		SET status = 'closed',
		    closing_time = NOW(),
		    actual_cash = $1,
		    expected_cash = opening_cash + COALESCE(total_sales, 0) + COALESCE((
		        SELECT SUM(CASE WHEN type = 'in' THEN amount ELSE -amount END)
		        FROM shift_cash_movements
		        WHERE shift_id = $3
		    ), 0),
		    difference = $1 - (opening_cash + COALESCE(total_sales, 0) + COALESCE((
		        SELECT SUM(CASE WHEN type = 'in' THEN amount ELSE -amount END)
		        FROM shift_cash_movements
		        WHERE shift_id = $3
		    ), 0)),
		    note = COALESCE(NULLIF($2, ''), note)
		WHERE id = $3 AND status = 'open'
	`, req.ActualCash, req.Note, shiftID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrShiftNotOpen
	}
	return nil
}

// RecordCashMovement records a mid-shift cash-in or cash-out movement for an open shift.
func (r *ShiftRepo) RecordCashMovement(ctx context.Context, shiftID, userID int64, moveType string, amount decimal.Decimal, reason string) (int64, error) {
	if amount.LessThanOrEqual(decimal.Zero) {
		return 0, ErrNegativeCash
	}
	var id int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO shift_cash_movements (shift_id, type, amount, reason, created_by)
		SELECT id, $2, $3, $4, NULLIF($5, 0)
		FROM shifts
		WHERE id = $1 AND status = 'open'
		RETURNING id
	`, shiftID, moveType, amount, reason, userID).Scan(&id)
	if err != nil {
		return 0, ErrShiftNotOpen
	}
	return id, nil
}

type ShiftCashMovement struct {
	ID        int64           `json:"id"`
	ShiftID   int64           `json:"shift_id"`
	Type      string          `json:"type"`
	Amount    decimal.Decimal `json:"amount"`
	Reason    string          `json:"reason"`
	CreatedAt string          `json:"created_at"`
}

// ListCashMovements returns mid-shift cash-in and cash-out movements for a shift.
func (r *ShiftRepo) ListCashMovements(ctx context.Context, shiftID int64) ([]ShiftCashMovement, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, shift_id, type, amount, COALESCE(reason, ''), created_at::text
		FROM shift_cash_movements
		WHERE shift_id = $1
		ORDER BY id DESC
	`, shiftID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ShiftCashMovement
	for rows.Next() {
		var m ShiftCashMovement
		if rows.Scan(&m.ID, &m.ShiftID, &m.Type, &m.Amount, &m.Reason, &m.CreatedAt) == nil {
			out = append(out, m)
		}
	}
	return out, nil
}
