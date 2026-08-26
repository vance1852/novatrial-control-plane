package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHTTPIdempotencyMismatchPreservesConflictCode(t *testing.T) {
	handler, authService, db := setupAPI(t)
	defer db.Close()
	session, err := authService.Login(context.Background(), "manager@test.local", "manager-password", "login-conflict")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 26, 10, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	if _, err := db.SQL().Exec("INSERT INTO trials(id,code,title,status,enrollment_limit,enrolled_count,version,created_at,updated_at) VALUES('trial-http','THTTP','HTTP','active',3,0,1,?,?)", now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.SQL().Exec("INSERT INTO sites(id,trial_id,code,name,timezone,status,capacity,enrolled_count,version,created_at,updated_at) VALUES('site-http','trial-http','SHTTP','HTTP Site','UTC','active',3,0,1,?,?)", now, now); err != nil {
		t.Fatal(err)
	}
	firstBody := map[string]any{"trial_id": "trial-http", "site_id": "site-http", "screening_code": "SCREEN-HTTP-1", "consent_version": "v1"}
	req1 := httptestRequestWithIdempotency(t, handler, session.Token, firstBody, "shared-http-key")
	if req1.Code != http.StatusCreated {
		t.Fatalf("first enrollment status=%d body=%s", req1.Code, req1.Body.String())
	}
	secondBody := map[string]any{"trial_id": "trial-http", "site_id": "site-http", "screening_code": "SCREEN-HTTP-2", "consent_version": "v1"}
	var body map[string]any
	req := httptestRequestWithIdempotency(t, handler, session.Token, secondBody, "shared-http-key")
	_ = json.Unmarshal(req.Body.Bytes(), &body)
	if req.Code != http.StatusConflict || body["code"] != "conflict" {
		t.Fatalf("idempotency mismatch mapped to status=%d body=%s, want 409 conflict", req.Code, req.Body.String())
	}
}

func httptestRequestWithIdempotency(t *testing.T, handler http.Handler, token string, body any, key string) *httptest.ResponseRecorder {
	t.Helper()
	encoded, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/enrollments", bytes.NewReader(encoded))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Idempotency-Key", key)
	req.Header.Set("X-Request-ID", "http-conflict")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}
