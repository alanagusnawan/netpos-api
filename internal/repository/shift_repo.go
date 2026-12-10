package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/netpos/kasir-api/internal/model"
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
	if req.StoreID == 0 {
		req.StoreID = 1
	}
	if req.WarehouseID == 0 {
		req.WarehouseID = 1
	}
	var id int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO shifts (cashier_id, store_id, warehouse_id, opening_cash, note)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, cashierID, req.StoreID, req.WarehouseID, req.OpeningCash, req.Note).Scan(&id)
	return id, err
}

func (r *ShiftRepo) Close(ctx context.Context, shiftID int64, req model.CloseShiftRequest) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE shifts
		SET status = 'closed',
		    closing_time = NOW(),
		    actual_cash = $1,
		    expected_cash = opening_cash + COALESCE(total_sales, 0),
		    difference = $1 - (opening_cash + COALESCE(total_sales, 0)),
		    note = COALESCE(NULLIF($2, ''), note)
		WHERE id = $3 AND status = 'open'
	`, req.ActualCash, req.Note, shiftID)
	return err
}
