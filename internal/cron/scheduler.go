package cron

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

func StartScheduler(ctx context.Context, pool *pgxpool.Pool) {
	cartTicker := time.NewTicker(1 * time.Minute)
	lowStockTicker := time.NewTicker(15 * time.Minute)
	defer cartTicker.Stop()
	defer lowStockTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-cartTicker.C:
			if _, err := pool.Exec(ctx, `SELECT release_expired_cart_reservations()`); err != nil {
				log.Debug().Err(err).Msg("cron release_expired_cart_reservations")
			}
		case <-lowStockTicker.C:
			checkLowStockNotifications(ctx, pool)
		}
	}
}

func checkLowStockNotifications(ctx context.Context, pool *pgxpool.Pool) {
	_, err := pool.Exec(ctx, `
		INSERT INTO notifications (role, store_id, warehouse_id, type, title, message)
		SELECT
			'manager'::user_role,
			w.store_id,
			i.warehouse_id,
			'low_stock',
			'Stok Menipis: ' || p.name,
			'Stok ' || p.name || ' di ' || w.name || ' tersisa ' || i.stock || ' (min ' || p.low_stock_threshold || ')'
		FROM inventory i
		JOIN products p ON p.id = i.product_id
		JOIN warehouses w ON w.id = i.warehouse_id
		WHERE p.deleted_at IS NULL
		  AND p.is_active = TRUE
		  AND p.low_stock_threshold > 0
		  AND i.stock <= p.low_stock_threshold
		  AND NOT EXISTS (
			SELECT 1 FROM notifications n
			WHERE n.type = 'low_stock'
			  AND n.title = 'Stok Menipis: ' || p.name
			  AND n.warehouse_id = i.warehouse_id
			  AND n.created_at::date = CURRENT_DATE
		  )
		LIMIT 20
	`)
	if err != nil {
		log.Debug().Err(err).Msg("cron checkLowStockNotifications")
	}
}
