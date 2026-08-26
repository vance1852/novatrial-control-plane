package worker

import (
	"context"
	"errors"
	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"log/slog"
	"testing"
	"time"
)

func TestWorkerTimeoutFinalizationReleasesRunningLease(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC)
	source := clock.NewFixed(now)
	w, err := New(db, source, Config{Owner: "timeout-worker", PollInterval: time.Millisecond, Lease: time.Millisecond, Logger: slog.Default(), Handlers: map[string]Handler{"slow": func(ctx context.Context, _ []byte) error { <-ctx.Done(); return errors.New("handler timed out") }}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.SQL().Exec("INSERT INTO jobs(id,kind,aggregate_id,payload,status,max_attempts,available_at,created_at,updated_at) VALUES('timeout-job','slow','ship-timeout','{}','queued',3,?,?,?)", now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	processed, err := w.ProcessOne(ctx)
	if err == nil && !processed {
		t.Fatal("job was not processed")
	}
	var status string
	var owner, until *string
	if err := db.SQL().QueryRow("SELECT status,lease_owner,lease_until FROM jobs WHERE id='timeout-job'").Scan(&status, &owner, &until); err != nil {
		t.Fatal(err)
	}
	if status == "running" {
		t.Fatalf("timed out job remained running with uncleared lease: %s", status)
	}
	if owner != nil || until != nil {
		t.Fatalf("timed out job still owns a lease: owner=%v until=%v", owner, until)
	}
}
