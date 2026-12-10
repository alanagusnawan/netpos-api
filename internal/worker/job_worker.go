package worker

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

type JobWorker struct {
	pool *pgxpool.Pool
}

func NewJobWorker(pool *pgxpool.Pool) *JobWorker {
	return &JobWorker{pool: pool}
}

func (w *JobWorker) Start(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.processNext(ctx)
		}
	}
}

func (w *JobWorker) processNext(ctx context.Context) {
	var jobID int64
	var jobType string
	err := w.pool.QueryRow(ctx, `SELECT id, job_type FROM claim_next_job()`).Scan(&jobID, &jobType)
	if err != nil {
		return
	}
	log.Info().Int64("job_id", jobID).Str("job_type", jobType).Msg("claimed background job")
	_, _ = w.pool.Exec(ctx, `UPDATE job_queue SET status = 'completed', completed_at = NOW() WHERE id = $1`, jobID)
}
