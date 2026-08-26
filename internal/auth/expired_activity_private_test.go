package auth

import (
	"context"
	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"testing"
	"time"
)

func TestExpiredAuthenticationDoesNotRefreshLastSeen(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	start := time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
	source := clock.NewFixed(start)
	service, err := NewService(db, source, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Bootstrap(ctx, "expired-user", "expired@test", "safe-password", RoleTrialManager); err != nil {
		t.Fatal(err)
	}
	session, err := service.Login(ctx, "expired@test", "safe-password", "expired-login")
	if err != nil {
		t.Fatal(err)
	}
	var before string
	if err := db.SQL().QueryRow("SELECT last_seen_at FROM sessions WHERE id=?", session.Principal.SessionID).Scan(&before); err != nil {
		t.Fatal(err)
	}
	source.Advance(2 * time.Minute)
	_, err = service.Authenticate(ctx, session.Token)
	if !apperr.IsCode(err, apperr.CodeUnauthorized) {
		t.Fatalf("expired token authentication returned %v", err)
	}
	var after string
	if err := db.SQL().QueryRow("SELECT last_seen_at FROM sessions WHERE id=?", session.Principal.SessionID).Scan(&after); err != nil {
		t.Fatal(err)
	}
	if after != before {
		t.Fatalf("expired authentication refreshed last_seen_at from %s to %s", before, after)
	}
}
