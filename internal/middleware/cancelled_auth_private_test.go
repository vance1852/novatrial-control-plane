package middleware

import (
	"context"
	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"net/http"
	"net/http/httptest"
	"testing"
)

type cancellationAwareAuthenticator struct{}

func (cancellationAwareAuthenticator) Authenticate(ctx context.Context, token string) (auth.Principal, error) {
	if err := ctx.Err(); err != nil {
		return auth.Principal{}, err
	}
	return auth.Principal{UserID: "reviewer-1", Email: "reviewer@example.test", Role: auth.RoleQualityReviewer, SessionID: "session-1"}, nil
}
func TestCancelledRequestCannotCrossAuthenticationBoundary(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; w.WriteHeader(http.StatusNoContent) })
	handler := Authenticate(cancellationAwareAuthenticator{}, next)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodGet, "/protected", nil).WithContext(ctx)
	request.Header.Set("Authorization", "Bearer valid-token")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if called {
		t.Fatal("cancelled request reached protected handler")
	}
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("cancelled authentication status=%d", response.Code)
	}
}
