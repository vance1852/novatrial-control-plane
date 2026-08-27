package worker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"github.com/vance1852/novatrial-control-plane/internal/ids"
)

type Handler func(context.Context, []byte) error

// clonePayload returns an independent copy of payload that the handler owns
// exclusively for its entire lifetime. The worker may reuse its read buffer
// for the next job immediately; the bytes the handler observes never alias
// state the worker mutates or recycles, so an asynchronous handler always
// sees the stable shipment_id it was dispatched with.
func clonePayload(payload []byte) []byte {
	clone := make([]byte, len(payload))
	copy(clone, payload)
	return clone
}

type Config struct {
	Owner               string
	PollInterval, Lease time.Duration
	Handlers            map[string]Handler
	Logger              *slog.Logger
}
type Worker struct {
	database *database.Database
	clock    clock.Clock
	config   Config
}

func New(database *database.Database, source clock.Clock, config Config) (*Worker, error) {
	if database == nil || source == nil || config.PollInterval <= 0 || config.Lease <= 0 {
		return nil, errors.New("worker dependencies are invalid")
	}
	if config.Owner == "" {
		config.Owner = ids.Must("worker")
	}
	if config.Logger == nil {
		config.Logger = slog.Default()
	}
	copyHandlers := map[string]Handler{}
	for kind, handler := range config.Handlers {
		copyHandlers[kind] = handler
	}
	config.Handlers = copyHandlers
	return &Worker{database: database, clock: source, config: config}, nil
}

func (worker *Worker) Run(ctx context.Context) error {
	ticker := time.NewTicker(worker.config.PollInterval)
	defer ticker.Stop()
	for {
		processed, err := worker.ProcessOne(ctx)
		if err != nil && !errors.Is(err, context.Canceled) {
			worker.config.Logger.Error("job processing failed", "error", err)
		}
		if processed {
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (worker *Worker) ProcessOne(ctx context.Context) (bool, error) {
	now := worker.clock.Now()
	var id, kind string
	var payload []byte
	var attempts, maxAttempts int
	err := worker.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx, `SELECT id,kind,payload,attempts,max_attempts FROM jobs WHERE (status IN ('queued','retrying') AND available_at<=?) OR (status='running' AND lease_until<=?) ORDER BY available_at,id LIMIT 1`, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
		if err := row.Scan(&id, &kind, &payload, &attempts, &maxAttempts); errors.Is(err, sql.ErrNoRows) {
			return sql.ErrNoRows
		} else if err != nil {
			return err
		}
		result, err := tx.ExecContext(ctx, "UPDATE jobs SET status='running',lease_owner=?,lease_until=?,attempts=attempts+1,updated_at=? WHERE id=? AND ((status IN ('queued','retrying') AND available_at<=?) OR (status='running' AND lease_until<=?))", worker.config.Owner, now.Add(worker.config.Lease).Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), id, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
		if err != nil {
			return err
		}
		count, _ := result.RowsAffected()
		if count != 1 {
			return sql.ErrNoRows
		}
		attempts++
		return nil
	})
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	handler := worker.config.Handlers[kind]
	if handler == nil {
		return true, worker.finish(ctx, id, attempts, maxAttempts, fmt.Errorf("no handler for job kind %s", kind))
	}
	runCtx, cancel := context.WithTimeout(ctx, worker.config.Lease)
	defer cancel()
	handlerPayload := clonePayload(payload)
	handleErr := handler(runCtx, handlerPayload)
	return true, worker.finish(ctx, id, attempts, maxAttempts, handleErr)
}

func (worker *Worker) finish(ctx context.Context, id string, attempts, maxAttempts int, handleErr error) error {
	now := worker.clock.Now()
	if handleErr == nil {
		result, err := worker.database.SQL().ExecContext(ctx, "UPDATE jobs SET status='succeeded',lease_owner=NULL,lease_until=NULL,last_error=NULL,updated_at=? WHERE id=? AND status='running' AND lease_owner=?", now.Format(time.RFC3339Nano), id, worker.config.Owner)
		if err != nil {
			return err
		}
		count, _ := result.RowsAffected()
		if count != 1 {
			return errors.New("job lease was lost")
		}
		return nil
	}
	status := "retrying"
	available := now.Add(time.Duration(attempts*attempts) * time.Second)
	if attempts >= maxAttempts {
		status = "failed"
	}
	result, err := worker.database.SQL().ExecContext(ctx, "UPDATE jobs SET status=?,available_at=?,lease_owner=NULL,lease_until=NULL,last_error=?,updated_at=? WHERE id=? AND status='running' AND lease_owner=?", status, available.Format(time.RFC3339Nano), handleErr.Error(), now.Format(time.RFC3339Nano), id, worker.config.Owner)
	if err != nil {
		return err
	}
	count, _ := result.RowsAffected()
	if count != 1 {
		return errors.New("job lease was lost")
	}
	return nil
}
