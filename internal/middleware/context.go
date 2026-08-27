package middleware

import (
	"context"
	"net/http"
	"strings"

	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"github.com/vance1852/novatrial-control-plane/internal/ids"
)

type contextKey string

const requestIDKey contextKey = "request_id"
const principalKey contextKey = "principal"

func attachRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDKey, requestID)
}

// RequestID propagates the X-Request-ID through the request lifecycle. The ID
// is attached to the original request context so the parent's cancellation
// signal and deadline travel alongside it: a request cancelled by the gateway
// remains cancelled for every downstream handler reading the ID.
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requestID := strings.TrimSpace(request.Header.Get("X-Request-ID"))
		if requestID == "" {
			requestID = ids.Must("request")
		}
		writer.Header().Set("X-Request-ID", requestID)
		requestContext := attachRequestID(request.Context(), requestID)
		next.ServeHTTP(writer, request.WithContext(requestContext))
	})
}
func RequestIDFrom(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey).(string)
	return value
}
func WithPrincipal(ctx context.Context, principal auth.Principal) context.Context {
	return context.WithValue(ctx, principalKey, principal)
}
func PrincipalFrom(ctx context.Context) (auth.Principal, bool) {
	value, ok := ctx.Value(principalKey).(auth.Principal)
	return value, ok
}
