package auth

import (
	"context"
	"errors"
	"fmt"
	"sync"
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

// TestConcurrentLoginIssuesUniqueTokens reproduces the reported race: two
// simultaneous logins previously shared a package-level encoding buffer and
// could receive identical or mutually-overwritten tokens, after which
// revoking one token invalidated the other. Each login must now receive an
// independent, separately revocable token.
func TestConcurrentLoginIssuesUniqueTokens(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	source := clock.NewFixed(time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC))
	service, err := NewService(db, source, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Bootstrap(ctx, "manager-1", "manager@example.test", "correct-password", RoleTrialManager); err != nil {
		t.Fatal(err)
	}

	const logins = 128
	sessions := make([]Session, logins)
	errs := make([]error, logins)
	done := make(chan struct{})

	go func() {
		var wg sync.WaitGroup
		wg.Add(logins)
		for i := 0; i < logins; i++ {
			i := i
			go func() {
				defer wg.Done()
				sessions[i], errs[i] = service.Login(ctx, "manager@example.test", "correct-password", fmt.Sprintf("request-%d", i))
			}()
		}
		wg.Wait()
		close(done)
	}()
	<-done

	for i := range errs {
		if errs[i] != nil {
			t.Fatalf("login %d: %v", i, errs[i])
		}
		if sessions[i].Token == "" {
			t.Fatalf("login %d produced empty token", i)
		}
	}

	seen := make(map[string]int, logins)
	for _, s := range sessions {
		seen[s.Token]++
	}
	if len(seen) != logins {
		t.Fatalf("expected %d distinct tokens, got %d (collisions: %v)", logins, len(seen), seen)
	}

	// Revoking one session's token must not affect any other session.
	if err := service.Logout(ctx, sessions[0].Token); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if _, err := service.Authenticate(ctx, sessions[0].Token); !apperr.IsCode(err, apperr.CodeUnauthorized) {
		t.Fatalf("revoked token accepted: %v", err)
	}
	for i := 1; i < logins; i++ {
		if _, err := service.Authenticate(ctx, sessions[i].Token); err != nil {
			t.Fatalf("session %d invalidated by unrelated logout: %v", i, err)
		}
	}
}
