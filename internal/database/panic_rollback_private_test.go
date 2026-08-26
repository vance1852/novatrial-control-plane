package database

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func TestTransactionPanicRollsBackBeforeRecovery(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	func() {
		defer func() {
			if recovered := recover(); recovered == nil {
				t.Fatal("expected transaction panic")
			}
		}()
		_ = db.WithinTx(ctx, nil, func(context.Context, *sql.Tx) error { panic("audit encoding failed") })
	}()
	queryCtx, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	var value int
	if err := db.SQL().QueryRowContext(queryCtx, "SELECT 1").Scan(&value); err != nil {
		t.Fatalf("connection remained occupied after recovered panic: %v", err)
	}
	if value != 1 {
		t.Fatalf("unexpected query value %d", value)
	}
}
