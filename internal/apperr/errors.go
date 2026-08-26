package apperr

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type Code string

const (
	CodeInvalid      Code = "invalid_argument"
	CodeUnauthorized Code = "unauthorized"
	CodeForbidden    Code = "forbidden"
	CodeNotFound     Code = "not_found"
	CodeConflict     Code = "conflict"
	CodePrecondition Code = "failed_precondition"
	CodeDeadline     Code = "deadline_exceeded"
	CodeCancelled    Code = "cancelled"
	CodeUnavailable  Code = "unavailable"
	CodeInternal     Code = "internal"
)

type Error struct {
	Code    Code
	Message string
	Cause   error
	Details map[string]string
}

func (err *Error) Error() string {
	if err == nil {
		return "<nil>"
	}
	if err.Cause == nil {
		return err.Message
	}
	return fmt.Sprintf("%s: %v", err.Message, err.Cause)
}

func (err *Error) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Cause
}

func New(code Code, message string) error {
	return &Error{Code: code, Message: message}
}

func Wrap(code Code, message string, cause error) error {
	if cause == nil {
		return nil
	}
	return &Error{Code: code, Message: message, Cause: cause}
}

func WithDetails(err error, details map[string]string) error {
	var app *Error
	if errors.As(err, &app) {
		copy := *app
		copy.Details = cloneDetails(details)
		return &copy
	}
	return &Error{Code: CodeInternal, Message: "operation failed", Cause: err, Details: cloneDetails(details)}
}

func cloneDetails(input map[string]string) map[string]string {
	if len(input) == 0 {
		return nil
	}
	result := make(map[string]string, len(input))
	for key, value := range input {
		result[key] = value
	}
	return result
}

func TransportCause(err error) error {
	var app *Error
	if errors.As(err, &app) && app.Cause != nil {
		return app.Cause
	}
	return err
}

func CodeOf(err error) Code {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.Canceled) {
		return CodeCancelled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return CodeDeadline
	}
	if errors.Is(err, sql.ErrNoRows) {
		return CodeNotFound
	}
	var app *Error
	if errors.As(err, &app) {
		return app.Code
	}
	return CodeInternal
}

func PublicMessage(err error) string {
	var app *Error
	if errors.As(err, &app) && app.Message != "" {
		return app.Message
	}
	switch CodeOf(err) {
	case CodeCancelled:
		return "request was cancelled"
	case CodeDeadline:
		return "request deadline was exceeded"
	case CodeNotFound:
		return "resource was not found"
	default:
		return "internal operation failed"
	}
}

func DetailsOf(err error) map[string]string {
	var app *Error
	if errors.As(err, &app) {
		return cloneDetails(app.Details)
	}
	return nil
}

func IsCode(err error, code Code) bool {
	return CodeOf(err) == code
}
