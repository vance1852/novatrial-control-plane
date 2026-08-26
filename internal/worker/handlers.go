package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"github.com/vance1852/novatrial-control-plane/internal/ids"
)

func Schedule(ctx context.Context, database *database.Database, kind, aggregateID string, payload []byte, maxAttempts int, now time.Time) error {
	if database == nil || kind == "" || aggregateID == "" || maxAttempts < 1 {
		return errors.New("job schedule input is invalid")
	}
	id, err := ids.New("job")
	if err != nil {
		return err
	}
	_, err = database.SQL().ExecContext(ctx, `INSERT INTO jobs(
		id, kind, aggregate_id, payload, status, attempts, max_attempts, available_at, created_at, updated_at
	) VALUES(?, ?, ?, ?, 'queued', 0, ?, ?, ?, ?)
	ON CONFLICT(kind, aggregate_id) DO UPDATE SET
		status = CASE WHEN jobs.status IN ('succeeded','failed','cancelled') THEN 'queued' ELSE jobs.status END,
		attempts = CASE WHEN jobs.status IN ('succeeded','failed','cancelled') THEN 0 ELSE jobs.attempts END,
		available_at = CASE WHEN jobs.status IN ('succeeded','failed','cancelled') THEN excluded.available_at ELSE jobs.available_at END,
		updated_at = excluded.updated_at`, id, kind, aggregateID, payload, maxAttempts,
		now.UTC().Format(time.RFC3339Nano), now.UTC().Format(time.RFC3339Nano), now.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("schedule %s job: %w", kind, err)
	}
	return nil
}

func SessionCleanupHandler(service *auth.Service) Handler {
	return func(ctx context.Context, _ []byte) error {
		if service == nil {
			return errors.New("auth service is unavailable")
		}
		_, err := service.Cleanup(ctx)
		return err
	}
}

func CarrierAcknowledgementHandler(database *database.Database) Handler {
	type payload struct {
		ShipmentID string `json:"shipment_id"`
	}
	return func(ctx context.Context, body []byte) error {
		if database == nil {
			return errors.New("database is unavailable")
		}
		var input payload
		if err := json.Unmarshal(body, &input); err != nil {
			return fmt.Errorf("decode carrier acknowledgement job: %w", err)
		}
		if input.ShipmentID == "" {
			return errors.New("shipment id is required")
		}
		var status string
		err := database.SQL().QueryRowContext(ctx, "SELECT status FROM shipments WHERE id = ?", input.ShipmentID).Scan(&status)
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("shipment no longer exists")
		}
		if err != nil {
			return fmt.Errorf("read dispatched shipment: %w", err)
		}
		if status != "dispatched" && status != "received" {
			return fmt.Errorf("shipment is in unexpected status %q", status)
		}
		return nil
	}
}

// timeoutFinalizationPolicy normalizes a handler's outcome so the job table can
// be finalized even when the handler exceeded its lease. A deadline error means
// the lease expired while the handler was still running; it is rewritten as a
// distinct, retryable timeout error so last_error records the real reason
// rather than the generic "context deadline exceeded".
func timeoutFinalizationPolicy(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("job handler exceeded lease timeout")
	}
	return err
}
