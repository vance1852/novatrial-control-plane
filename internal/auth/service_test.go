package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
)

func TestSessionLifecycleLoginAuthenticateLogoutAndExpiry(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC)
	source := clock.NewFixed(now)
	service, err := NewService(db, source, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Bootstrap(ctx, "manager-1", "manager@example.test", "correct-password", RoleTrialManager); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Login(ctx, "manager@example.test", "wrong-password", "request-1"); !apperr.IsCode(err, apperr.CodeUnauthorized) {
		t.Fatalf("expected unauthorized, got %v", err)
	}
	session, err := service.Login(ctx, "manager@example.test", "correct-password", "request-2")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if session.Token == "" || session.Principal.Role != RoleTrialManager {
		t.Fatalf("unexpected session: %+v", session)
	}
	principal, err := service.Authenticate(ctx, session.Token)
	if err != nil {
		t.Fatalf("authenticate: %v", err)
	}
	if principal.UserID != "manager-1" || !principal.HasRole(RoleTrialManager) {
		t.Fatalf("unexpected principal: %+v", principal)
	}
	if err := service.Logout(ctx, session.Token); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := service.Authenticate(ctx, session.Token); !apperr.IsCode(err, apperr.CodeUnauthorized) {
		t.Fatalf("revoked token accepted: %v", err)
	}
	second, err := service.Login(ctx, "manager@example.test", "correct-password", "request-3")
	if err != nil {
		t.Fatal(err)
	}
	source.Advance(2 * time.Hour)
	if _, err := service.Authenticate(ctx, second.Token); !apperr.IsCode(err, apperr.CodeUnauthorized) {
		t.Fatalf("expired token accepted: %v", err)
	}
	removed, err := service.Cleanup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if removed < 2 {
		t.Fatalf("expected cleanup of revoked and expired sessions, got %d", removed)
	}
}

func TestPasswordAndPrincipalValidation(t *testing.T) {
	if _, err := HashPassword("short"); err == nil {
		t.Fatal("expected short password rejection")
	}
	hash, err := HashPassword("a-long-password")
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyPassword(hash, "a-long-password"); err != nil {
		t.Fatal(err)
	}
	if err := VerifyPassword(hash, "other-password"); err == nil {
		t.Fatal("expected password mismatch")
	}
	principal := Principal{UserID: "u", Email: "u@example.test", Role: RoleTrialManager, SessionID: "s", ExpiresAt: time.Now().Add(time.Hour)}
	if err := principal.Validate(); err != nil {
		t.Fatal(err)
	}
	principal.Role = "unknown"
	if err := principal.Validate(); err == nil {
		t.Fatal("expected invalid role")
	}
	if !errors.Is(apperr.Wrap(apperr.CodeInternal, "wrapped", context.Canceled), context.Canceled) {
		t.Fatal("error chain lost context cancellation")
	}
}
