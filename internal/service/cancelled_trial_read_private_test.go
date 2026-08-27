package service

import (
	"context"
	"errors"
	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"testing"
	"time"
)

func TestCancelledTrialReadStopsBeforeDatabaseAccess(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 8, 26, 13, 0, 0, 0, time.UTC)
	_, err = db.SQL().ExecContext(ctx, "INSERT INTO trials(id,code,title,status,enrollment_limit,enrolled_count,version,created_at,updated_at) VALUES('trial-cancel','CANCEL','取消传播试验','active',10,0,1,?,?)", now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	service, err := New(db, clock.NewFixed(now))
	if err != nil {
		t.Fatal(err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = service.GetTrial(cancelled, "trial-cancel")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled trial read returned err=%v", err)
	}
	item, err := service.GetTrial(ctx, "trial-cancel")
	if err != nil || item.ID != "trial-cancel" {
		t.Fatalf("normal trial read item=%+v err=%v", item, err)
	}
}
