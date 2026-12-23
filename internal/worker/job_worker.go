package worker

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

type JobWorker struct {
	pool   *pgxpool.Pool
	client *http.Client
}

func NewJobWorker(pool *pgxpool.Pool) *JobWorker {
	return &JobWorker{
		pool:   pool,
		client: &http.Client{Timeout: 5 * time.Second},
	}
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
	err := w.pool.QueryRow(ctx, `
		UPDATE job_queue
		SET status = 'processing', started_at = NOW(), attempts = attempts + 1
		WHERE id = (
			SELECT id FROM job_queue
			WHERE status = 'pending' AND scheduled_at <= NOW()
			ORDER BY priority DESC, id ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING id, job_type
	`).Scan(&jobID, &jobType)
	if err != nil {
		return
	}
	log.Info().Int64("job_id", jobID).Str("job_type", jobType).Msg("claimed background job")

	if err := w.executeJob(ctx, jobID, jobType); err != nil {
		log.Error().Err(err).Int64("job_id", jobID).Str("job_type", jobType).Msg("background job failed")
		_, _ = w.pool.Exec(ctx, `
			UPDATE job_queue
			SET status = 'failed', error_message = $2
			WHERE id = $1
		`, jobID, err.Error())
		return
	}

	_, _ = w.pool.Exec(ctx, `UPDATE job_queue SET status = 'completed', completed_at = NOW() WHERE id = $1`, jobID)
}

func (w *JobWorker) executeJob(ctx context.Context, jobID int64, jobType string) error {
	switch jobType {
	case "release_expired_cart_reservations":
		_, err := w.pool.Exec(ctx, `SELECT release_expired_cart_reservations()`)
		return err
	case "cleanup_old_jobs":
		_, err := w.pool.Exec(ctx, `DELETE FROM job_queue WHERE status = 'completed' AND completed_at < NOW() - INTERVAL '30 days'`)
		return err
	case "dispatch_webhook":
		return w.dispatchWebhooks(ctx, jobID)
	default:
		log.Warn().Str("job_type", jobType).Msg("no specific handler for job type, marking completed")
		return nil
	}
}

func (w *JobWorker) dispatchWebhooks(ctx context.Context, jobID int64) error {
	var payloadBytes []byte
	_ = w.pool.QueryRow(ctx, `SELECT COALESCE(payload::text, '{}')::bytea FROM job_queue WHERE id = $1`, jobID).Scan(&payloadBytes)
	if len(payloadBytes) == 0 {
		payloadBytes, _ = json.Marshal(map[string]any{"job_id": jobID, "timestamp": time.Now().UTC()})
	}

	rows, err := w.pool.Query(ctx, `SELECT url FROM webhook_endpoints WHERE is_active = TRUE`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var lastErr error
	for rows.Next() {
		var targetURL string
		if rows.Scan(&targetURL) != nil || targetURL == "" {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(payloadBytes))
		if err != nil {
			lastErr = err
			continue
		}
		req.Header.Set("Content-Type", "application/json")
		if secret := os.Getenv("WEBHOOK_SECRET"); secret != "" {
			mac := hmac.New(sha256.New, []byte(secret))
			_, _ = mac.Write(payloadBytes)
			req.Header.Set("X-NetPOS-Signature", "sha256="+hex.EncodeToString(mac.Sum(nil)))
		}
		resp, err := w.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		_ = resp.Body.Close()
	}
	return lastErr
}
