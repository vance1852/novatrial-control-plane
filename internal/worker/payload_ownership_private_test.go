package worker

import (
	"context"
	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"log/slog"
	"testing"
	"time"
)

func TestWorkerHandlerOwnsPayloadAfterDispatch(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 8, 26, 17, 0, 0, 0, time.UTC)
	captured := make(chan []byte, 1)
	handler := func(_ context.Context, payload []byte) error { captured <- payload; return nil }
	w, err := New(db, clock.NewFixed(now), Config{Owner: "payload-worker", PollInterval: time.Millisecond, Lease: time.Minute, Logger: slog.Default(), Handlers: map[string]Handler{"carrier_ack": handler}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.SQL().Exec("INSERT INTO jobs(id,kind,aggregate_id,payload,status,max_attempts,available_at,created_at,updated_at) VALUES('job-payload','carrier_ack','shipment-original',?,'queued',3,?,?,?)", []byte(`{"shipment_id":"shipment-original"}`), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	processed, err := w.ProcessOne(ctx)
	if err != nil || !processed {
		t.Fatalf("process job processed=%v err=%v", processed, err)
	}
	payload := <-captured
	if string(payload) != `{"shipment_id":"shipment-original"}` {
		t.Fatalf("handler payload changed after dispatch: %q", payload)
	}
}
