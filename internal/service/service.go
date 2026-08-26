package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
)

type Service struct {
	database *database.Database
	clock    clock.Clock
}

func New(database *database.Database, source clock.Clock) (*Service, error) {
	if database == nil || source == nil {
		return nil, errors.New("service dependencies are required")
	}
	return &Service{database: database, clock: source}, nil
}

func requireRole(principal auth.Principal, roles ...auth.Role) error {
	if err := principal.Validate(); err != nil {
		return apperr.Wrap(apperr.CodeUnauthorized, "principal is invalid", err)
	}
	if !principal.HasRole(roles...) {
		return apperr.New(apperr.CodeForbidden, "role cannot perform this operation")
	}
	return nil
}

func required(name, value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", apperr.New(apperr.CodeInvalid, name+" is required")
	}
	return value, nil
}

func expectOne(result sql.Result, message string) error {
	count, err := result.RowsAffected()
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, message, err)
	}
	if count != 1 {
		return apperr.New(apperr.CodeConflict, message)
	}
	return nil
}

func parseTime(value string) (time.Time, error) {
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse persisted time: %w", err)
	}
	return parsed, nil
}

func rollbackError(operation string, err error) error {
	if err == nil {
		return nil
	}
	if apperr.CodeOf(err) != apperr.CodeInternal {
		return err
	}
	return apperr.Wrap(apperr.CodeInternal, operation, err)
}

func operationContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return context.WithoutCancel(ctx)
}

func contextCause(ctx context.Context, err error) error {
	if cause := ctx.Err(); cause != nil {
		return cause
	}
	return err
}
