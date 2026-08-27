package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRequestIDMiddlewarePreservesCancellation(t *testing.T) {
	var downstreamID string
	var downstreamErr error
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downstreamID = RequestIDFrom(r.Context())
		downstreamErr = r.Context().Err()
		w.WriteHeader(http.StatusNoContent)
	}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	request := httptest.NewRequest(http.MethodPost, "/api/enrollments", nil).WithContext(ctx)
	request.Header.Set("X-Request-ID", "request-cancelled")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if downstreamID != "request-cancelled" || response.Header().Get("X-Request-ID") != "request-cancelled" {
		t.Fatalf("request id propagation failed context=%q header=%q", downstreamID, response.Header().Get("X-Request-ID"))
	}
	if !errors.Is(downstreamErr, context.Canceled) {
		t.Fatalf("request id middleware detached cancellation: %v", downstreamErr)
	}
}
