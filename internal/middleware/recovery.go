package middleware

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

type trackingWriter struct {
	http.ResponseWriter
	committed bool
}

func (writer *trackingWriter) WriteHeader(status int) {
	writer.committed = true
	writer.ResponseWriter.WriteHeader(status)
}

func writePanicResponse(writer http.ResponseWriter, requestID string) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(writer).Encode(map[string]string{"code": "internal", "message": "internal operation failed", "request_id": requestID})
}

func Recover(logger *slog.Logger, next http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		tracked := &trackingWriter{ResponseWriter: writer}
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("request panic", "request_id", RequestIDFrom(request.Context()), "panic", recovered)
				writePanicResponse(tracked, RequestIDFrom(request.Context()))
			}
		}()
		next.ServeHTTP(tracked, request)
	})
}

func AccessLog(logger *slog.Logger, next http.Handler) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		started := time.Now()
		next.ServeHTTP(writer, request)
		logger.Info("request completed", "request_id", RequestIDFrom(request.Context()), "method", request.Method, "path", request.URL.Path, "duration_ms", time.Since(started).Milliseconds())
	})
}
