package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func SetRLSContext(ctx context.Context, tx pgx.Tx, userID int64, role string) error {
	_, err := tx.Exec(ctx, `SELECT set_config('app.current_user_id', $1, true), set_config('app.current_role', $2, true)`,
		userID, role)
	return err
}
