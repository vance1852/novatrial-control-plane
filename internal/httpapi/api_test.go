package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"github.com/vance1852/novatrial-control-plane/internal/service"
)

func setupAPI(t *testing.T) (http.Handler, *auth.Service, *database.Database) {
	t.Helper()
	db, err := database.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	source := clock.NewFixed(time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC))
	authService, err := auth.NewService(db, source, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := authService.Bootstrap(context.Background(), "manager", "manager@test.local", "manager-password", auth.RoleTrialManager); err != nil {
		t.Fatal(err)
	}
	operations, err := service.New(db, source)
	if err != nil {
		t.Fatal(err)
	}
	return New(authService, operations, db, slog.New(slog.NewTextHandler(io.Discard, nil))), authService, db
}
func request(t *testing.T, handler http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(encoded)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Request-ID", "http-test")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
func TestHealthReadinessAuthenticationAndRoleMapping(t *testing.T) {
	handler, authService, db := setupAPI(t)
	defer db.Close()
	for _, path := range []string{"/healthz", "/readyz"} {
		response := request(t, handler, http.MethodGet, path, "", nil)
		if response.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, response.Code, response.Body.String())
		}
		if response.Header().Get("X-Request-ID") != "http-test" {
			t.Fatalf("request id not propagated")
		}
	}
	unauthorized := request(t, handler, http.MethodGet, "/api/trials", "", nil)
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("expected unauthorized, got %d", unauthorized.Code)
	}
	session, err := authService.Login(context.Background(), "manager@test.local", "manager-password", "login")
	if err != nil {
		t.Fatal(err)
	}
	created := request(t, handler, http.MethodPost, "/api/trials", session.Token, map[string]any{"code": "NOVA-HTTP", "title": "HTTP trial", "enrollment_limit": 5})
	if created.Code != http.StatusCreated {
		t.Fatalf("create trial: %d %s", created.Code, created.Body.String())
	}
	listed := request(t, handler, http.MethodGet, "/api/trials?limit=10", session.Token, nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("list trials: %d %s", listed.Code, listed.Body.String())
	}
	logout := request(t, handler, http.MethodPost, "/api/logout", session.Token, nil)
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout: %d %s", logout.Code, logout.Body.String())
	}
	revoked := request(t, handler, http.MethodGet, "/api/trials", session.Token, nil)
	if revoked.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token accepted: %d", revoked.Code)
	}
}
func TestJSONErrorsHaveStableCodeMessageAndRequestID(t *testing.T) {
	handler, authService, db := setupAPI(t)
	defer db.Close()
	session, err := authService.Login(context.Background(), "manager@test.local", "manager-password", "login")
	if err != nil {
		t.Fatal(err)
	}
	response := request(t, handler, http.MethodPost, "/api/trials", session.Token, map[string]any{"code": "", "title": "missing code", "enrollment_limit": 0})
	if response.Code != http.StatusBadRequest {
		t.Fatalf("expected bad request: %d %s", response.Code, response.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["code"] != "invalid_argument" || payload["request_id"] != "http-test" || payload["message"] == "" {
		t.Fatalf("unexpected error contract: %+v", payload)
	}
}
