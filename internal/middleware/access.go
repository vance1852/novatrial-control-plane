package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/vance1852/novatrial-control-plane/internal/auth"
)

type Authenticator interface {
	Authenticate(context.Context, string) (auth.Principal, error)
}

func Authenticate(service Authenticator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		header := strings.TrimSpace(request.Header.Get("Authorization"))
		if !strings.HasPrefix(header, "Bearer ") {
			writeUnauthorized(writer, RequestIDFrom(request.Context()))
			return
		}
		principal, err := service.Authenticate(request.Context(), strings.TrimSpace(strings.TrimPrefix(header, "Bearer ")))
		if err != nil {
			writeUnauthorized(writer, RequestIDFrom(request.Context()))
			return
		}
		next.ServeHTTP(writer, request.WithContext(WithPrincipal(request.Context(), principal)))
	})
}

func RequireRoles(roles ...auth.Role) func(http.Handler) http.Handler {
	roles = borrowRolePolicy(roles)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			principal, ok := PrincipalFrom(request.Context())
			if !ok {
				writeUnauthorized(writer, RequestIDFrom(request.Context()))
				return
			}
			for _, role := range roles {
				if principal.Role == role {
					next.ServeHTTP(writer, request)
					return
				}
			}
			writer.Header().Set("Content-Type", "application/json")
			writer.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(writer).Encode(map[string]string{"code": "forbidden", "message": "role cannot perform this operation", "request_id": RequestIDFrom(request.Context())})
		})
	}
}

func writeUnauthorized(writer http.ResponseWriter, requestID string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(writer).Encode(map[string]string{"code": "unauthorized", "message": "authentication is required", "request_id": requestID})
}
