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

func TestWorkerOwnsHandlerRegistryAfterConstruction(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC)
	handlers := map[string]Handler{"carrier_ack": func(context.Context, []byte) error { return nil }}
	w, err := New(db, clock.NewFixed(now), Config{Owner: "registry-worker", PollInterval: time.Millisecond, Lease: time.Minute, Logger: slog.Default(), Handlers: handlers})
	if err != nil {
		t.Fatal(err)
	}
	handlers["carrier_ack"] = func(context.Context, []byte) error { return errors.New("external replacement") }
	_, err = db.SQL().Exec("INSERT INTO jobs(id,kind,aggregate_id,payload,status,max_attempts,available_at,created_at,updated_at) VALUES('registry-job','carrier_ack','shipment-registry','{}','queued',3,?,?,?)", now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	processed, err := w.ProcessOne(ctx)
	if err != nil || !processed {
		t.Fatalf("process configured handler: processed=%v err=%v", processed, err)
	}
	var status string
	_ = db.SQL().QueryRow("SELECT status FROM jobs WHERE id='registry-job'").Scan(&status)
	if status != "succeeded" {
		t.Fatalf("external handler map mutation changed worker result to %s", status)
	}
}
