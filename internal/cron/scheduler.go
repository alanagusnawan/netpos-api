package cron

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

func StartScheduler(ctx context.Context, pool *pgxpool.Pool) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, err := pool.Exec(ctx, `SELECT release_expired_cart_reservations()`); err != nil {
				log.Debug().Err(err).Msg("cron release_expired_cart_reservations")
			}
		}
	}
}
