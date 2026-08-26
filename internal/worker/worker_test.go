package worker

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
)

func TestWorkerRetriesThenSucceedsAndRecoversLease(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC)
	source := clock.NewFixed(now)
	attempts := 0
	worker, err := New(db, source, Config{Owner: "worker-1", PollInterval: time.Millisecond, Lease: time.Minute, Logger: slog.Default(), Handlers: map[string]Handler{"controlled": func(context.Context, []byte) error {
		attempts++
		if attempts == 1 {
			return errors.New("temporary")
		}
		return nil
	}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.SQL().Exec("INSERT INTO jobs(id,kind,aggregate_id,payload,status,max_attempts,available_at,created_at,updated_at) VALUES('job-1','controlled','a','{}','queued',3,?,?,?)", now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	processed, err := worker.ProcessOne(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !processed {
		t.Fatal("job was not processed")
	}
	var status string
	db.SQL().QueryRow("SELECT status FROM jobs WHERE id='job-1'").Scan(&status)
	if status != "retrying" {
		t.Fatalf("expected retrying, got %s", status)
	}
	source.Advance(time.Second)
	processed, err = worker.ProcessOne(ctx)
	if err != nil || !processed {
		t.Fatalf("retry: %v %v", processed, err)
	}
	db.SQL().QueryRow("SELECT status FROM jobs WHERE id='job-1'").Scan(&status)
	if status != "succeeded" {
		t.Fatalf("expected succeeded, got %s", status)
	}
	_, err = db.SQL().Exec("INSERT INTO jobs(id,kind,aggregate_id,payload,status,attempts,max_attempts,available_at,lease_owner,lease_until,created_at,updated_at) VALUES('job-2','controlled','b','{}','running',0,3,?,'crashed',?,?,?)", now.Format(time.RFC3339Nano), now.Add(-time.Minute).Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	processed, err = worker.ProcessOne(ctx)
	if err != nil || !processed {
		t.Fatalf("recover lease: %v %v", processed, err)
	}
}

// TestWorkerTimeoutFinalizesAsRetrying reproduces the zombie-task bug: when a
// handler exceeds its lease, runCtx is already deadline-exceeded by the time
// finish runs, so the UPDATE must not be issued on that context. The job must
// still transition to retrying so a later poll can retry it.
func TestWorkerTimeoutFinalizesAsRetrying(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC)
	source := clock.NewFixed(now)
	worker, err := New(db, source, Config{Owner: "worker-1", PollInterval: time.Millisecond, Lease: 5 * time.Millisecond, Logger: slog.Default(), Handlers: map[string]Handler{"slow": func(c context.Context, _ []byte) error {
		<-c.Done()
		return c.Err()
	}}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.SQL().Exec("INSERT INTO jobs(id,kind,aggregate_id,payload,status,max_attempts,available_at,created_at,updated_at) VALUES('job-t','slow','a','{}','queued',3,?,?,?)", now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	processed, err := worker.ProcessOne(ctx)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if !processed {
		t.Fatal("job was not processed")
	}
	var status, lastError string
	db.SQL().QueryRow("SELECT status,last_error FROM jobs WHERE id='job-t'").Scan(&status, &lastError)
	if status != "retrying" {
		t.Fatalf("expected retrying after lease timeout, got %q", status)
	}
	if lastError == "" || lastError == "context deadline exceeded" {
		t.Fatalf("expected normalized timeout error, got %q", lastError)
	}
}

// TestWorkerTimeoutFinalizesAsFailed verifies a job that times out on its last
// attempt is finalized as failed rather than left running.
func TestWorkerTimeoutFinalizesAsFailed(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC)
	source := clock.NewFixed(now)
	worker, err := New(db, source, Config{Owner: "worker-1", PollInterval: time.Millisecond, Lease: 5 * time.Millisecond, Logger: slog.Default(), Handlers: map[string]Handler{"slow": func(c context.Context, _ []byte) error {
		<-c.Done()
		return c.Err()
	}}})
	if err != nil {
		t.Fatal(err)
	}
	// Running with attempts already at the max means the timeout must finalize as failed.
	_, err = db.SQL().Exec("INSERT INTO jobs(id,kind,aggregate_id,payload,status,attempts,max_attempts,available_at,created_at,updated_at) VALUES('job-f','slow','a','{}','queued',4,5,?,?,?)", now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	processed, err := worker.ProcessOne(ctx)
	if err != nil {
		t.Fatalf("process: %v", err)
	}
	if !processed {
		t.Fatal("job was not processed")
	}
	var status string
	db.SQL().QueryRow("SELECT status FROM jobs WHERE id='job-f'").Scan(&status)
	if status != "failed" {
		t.Fatalf("expected failed after final timeout, got %q", status)
	}
}

