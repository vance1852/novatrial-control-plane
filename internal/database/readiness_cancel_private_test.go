package database

import (
	"context"
	"errors"
	"testing"
)

func TestReadinessHonorsCallerCancellation(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := db.Ready(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled readiness returned %v", err)
	}
	if err := db.Ready(ctx); err != nil {
		t.Fatalf("normal readiness failed: %v", err)
	}
}
