package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/netpos/kasir-api/internal/model"
)

type CustomerRepo struct {
	pool *pgxpool.Pool
}

func NewCustomerRepo(pool *pgxpool.Pool) *CustomerRepo {
	return &CustomerRepo{pool: pool}
}

func (r *CustomerRepo) List(ctx context.Context, search string, limit, offset int) ([]model.Customer, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, '', name, phone, email, credit_limit, current_debt, 0, is_active
		FROM customers
		WHERE is_active = TRUE
		  AND ($1 = '' OR name ILIKE '%' || $1 || '%' OR phone ILIKE '%' || $1 || '%')
		ORDER BY id DESC
		LIMIT $2 OFFSET $3
	`, search, limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []model.Customer
	for rows.Next() {
		var c model.Customer
		if err := rows.Scan(&c.ID, &c.Code, &c.Name, &c.Phone, &c.Email, &c.CreditLimit, &c.CurrentDebt, &c.Points, &c.IsActive); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}

func (r *CustomerRepo) Create(ctx context.Context, req model.CreateCustomerRequest) (int64, error) {
	var id int64
	err := r.pool.QueryRow(ctx, `
		INSERT INTO customers (name, phone, email, credit_limit)
		VALUES ($1, $2, $3, $4)
		RETURNING id
	`, req.Name, req.Phone, req.Email, req.CreditLimit).Scan(&id)
	return id, err
}
