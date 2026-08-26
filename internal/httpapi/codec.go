package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/middleware"
)

type errorResponse struct {
	Code      apperr.Code       `json:"code"`
	Message   string            `json:"message"`
	RequestID string            `json:"request_id"`
	Details   map[string]string `json:"details,omitempty"`
}

func decode(writer http.ResponseWriter, request *http.Request, target any) error {
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return apperr.Wrap(apperr.CodeInvalid, "request body is invalid", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return apperr.New(apperr.CodeInvalid, "request body must contain one JSON value")
	}
	return nil
}
func respond(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	if value != nil {
		_ = json.NewEncoder(writer).Encode(value)
	}
}
func fail(writer http.ResponseWriter, request *http.Request, err error) {
	err = apperr.TransportCause(err)
	code := apperr.CodeOf(err)
	status := http.StatusInternalServerError
	switch code {
	case apperr.CodeInvalid:
		status = http.StatusBadRequest
	case apperr.CodeUnauthorized:
		status = http.StatusUnauthorized
	case apperr.CodeForbidden:
		status = http.StatusForbidden
	case apperr.CodeNotFound:
		status = http.StatusNotFound
	case apperr.CodeConflict:
		status = http.StatusConflict
	case apperr.CodePrecondition:
		status = http.StatusPreconditionFailed
	case apperr.CodeDeadline:
		status = http.StatusGatewayTimeout
	case apperr.CodeCancelled:
		status = 499
	case apperr.CodeUnavailable:
		status = http.StatusServiceUnavailable
	}
	respond(writer, status, errorResponse{Code: code, Message: apperr.PublicMessage(err), RequestID: middleware.RequestIDFrom(request.Context()), Details: apperr.DetailsOf(err)})
}
