package idempotency

import (
	"context"
	"database/sql"
	"errors"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"testing"
	"time"
)

func TestOriginalOwnerKeepsLiveIdempotencyLease(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 8, 26, 12, 0, 0, 0, time.UTC)
	scope := Scope("manager-1", "POST", "/participants")
	hash := RequestHash([]byte(`{"site":"site-1"}`))
	within := func(fn func(*sql.Tx) error) error {
		return db.WithinTx(ctx, nil, func(_ context.Context, tx *sql.Tx) error { return fn(tx) })
	}
	if err := within(func(tx *sql.Tx) error {
		_, err := Begin(ctx, tx, scope, "enroll-key", hash, "node-a", now, time.Minute)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := within(func(tx *sql.Tx) error {
		_, err := Begin(ctx, tx, scope, "enroll-key", hash, "node-a", now.Add(10*time.Second), time.Minute)
		return err
	}); err != nil {
		t.Fatalf("same owner reentry: %v", err)
	}
	err = within(func(tx *sql.Tx) error {
		_, err := Begin(ctx, tx, scope, "enroll-key", hash, "node-b", now.Add(11*time.Second), time.Minute)
		return err
	})
	if !errors.Is(err, ErrInProgress) {
		t.Fatalf("second node acquired live lease: %v", err)
	}
	if err := within(func(tx *sql.Tx) error {
		return Complete(ctx, tx, scope, "enroll-key", "node-a", 201, []byte(`{}`), now.Add(12*time.Second))
	}); err != nil {
		t.Fatalf("original owner lost completion right: %v", err)
	}
	var owner, status string
	if err := db.SQL().QueryRow("SELECT owner_token,status FROM idempotency_keys WHERE scope=? AND key=?", scope, "enroll-key").Scan(&owner, &status); err != nil {
		t.Fatal(err)
	}
	if owner != "node-a" || status != "completed" {
		t.Fatalf("unexpected persisted lease owner=%s status=%s", owner, status)
	}
}
