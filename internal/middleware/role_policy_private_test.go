package middleware

import (
	"context"
	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRolePolicyIsImmutableAfterMiddlewareConstruction(t *testing.T) {
	roles := []auth.Role{auth.RoleTrialManager}
	called := false
	protected := RequireRoles(roles...)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true; w.WriteHeader(http.StatusNoContent) }))
	roles[0] = auth.RoleQualityReviewer
	principal := auth.Principal{UserID: "reviewer-1", Email: "reviewer@example.test", Role: auth.RoleQualityReviewer, SessionID: "session-1", ExpiresAt: time.Now().Add(time.Hour)}
	request := httptest.NewRequest(http.MethodPost, "/api/trials", nil).WithContext(WithPrincipal(context.Background(), principal))
	response := httptest.NewRecorder()
	protected.ServeHTTP(response, request)
	if called {
		t.Fatal("external role slice mutation changed mounted policy")
	}
	if response.Code != http.StatusForbidden {
		t.Fatalf("quality reviewer status=%d", response.Code)
	}
}
