package auth

import (
	"context"
	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"sync"
	"testing"
	"time"
)

func TestConcurrentLoginsReceiveIndependentTokens(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 8, 26, 16, 0, 0, 0, time.UTC)
	service, err := NewService(db, clock.NewFixed(now), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Bootstrap(ctx, "manager", "manager@example.test", "strong-password", RoleTrialManager); err != nil {
		t.Fatal(err)
	}
	tokens := make([]string, 2)
	errs := make([]error, 2)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			session, err := service.Login(ctx, "manager@example.test", "strong-password", "request")
			errs[i] = err
			tokens[i] = session.Token
		}(i)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("login %d: %v", i, err)
		}
	}
	if tokens[0] == "" || tokens[1] == "" || tokens[0] == tokens[1] {
		t.Fatalf("concurrent tokens are not independent: %q %q", tokens[0], tokens[1])
	}
	for i, token := range tokens {
		if _, err := service.Authenticate(ctx, token); err != nil {
			t.Fatalf("authenticate token %d: %v", i, err)
		}
	}
}
