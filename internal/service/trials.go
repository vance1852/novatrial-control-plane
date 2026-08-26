package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/audit"
	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"github.com/vance1852/novatrial-control-plane/internal/ids"
)

type Trial struct {
	ID, Code, Title, Status        string
	EnrollmentLimit, EnrolledCount int
	Version                        int64
	CreatedAt, UpdatedAt           time.Time
}
type Site struct {
	ID, TrialID, Code, Name, Timezone, Status string
	Capacity, EnrolledCount                   int
	Version                                   int64
	CreatedAt, UpdatedAt                      time.Time
}
type CreateTrialInput struct {
	Code            string `json:"code"`
	Title           string `json:"title"`
	EnrollmentLimit int    `json:"enrollment_limit"`
	RequestID       string `json:"-"`
}
type CreateSiteInput struct {
	TrialID   string `json:"trial_id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Timezone  string `json:"timezone"`
	Capacity  int    `json:"capacity"`
	RequestID string `json:"-"`
}

func (service *Service) CreateTrial(ctx context.Context, principal auth.Principal, input CreateTrialInput) (Trial, error) {
	if err := requireRole(principal, auth.RoleTrialManager); err != nil {
		return Trial{}, err
	}
	code, err := required("trial code", input.Code)
	if err != nil {
		return Trial{}, err
	}
	title, err := required("trial title", input.Title)
	if err != nil {
		return Trial{}, err
	}
	requestID, err := required("request id", input.RequestID)
	if err != nil {
		return Trial{}, err
	}
	if input.EnrollmentLimit < 1 {
		return Trial{}, apperr.New(apperr.CodeInvalid, "enrollment limit must be positive")
	}
	id, err := ids.New("trial")
	if err != nil {
		return Trial{}, err
	}
	now := service.clock.Now()
	trial := Trial{ID: id, Code: code, Title: title, Status: "draft", EnrollmentLimit: input.EnrollmentLimit, Version: 1, CreatedAt: now, UpdatedAt: now}
	err = service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "INSERT INTO trials(id, code, title, status, enrollment_limit, created_at, updated_at) VALUES(?, ?, ?, 'draft', ?, ?, ?)", trial.ID, trial.Code, trial.Title, trial.EnrollmentLimit, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
		if err != nil {
			return apperr.Wrap(apperr.CodeConflict, "trial code already exists", err)
		}
		auditID, err := ids.New("audit")
		if err != nil {
			return err
		}
		return audit.Insert(ctx, tx, audit.Event{ID: auditID, ActorID: principal.UserID, Action: "trial.created", ObjectType: "trial", ObjectID: trial.ID, Result: "success", RequestID: requestID, Metadata: map[string]string{"code": trial.Code}, OccurredAt: now})
	})
	if err != nil {
		return Trial{}, rollbackError("create trial", err)
	}
	return trial, nil
}

func (service *Service) ActivateTrial(ctx context.Context, principal auth.Principal, trialID, requestID string, expectedVersion int64) error {
	if err := requireRole(principal, auth.RoleTrialManager); err != nil {
		return err
	}
	if _, err := required("trial id", trialID); err != nil {
		return err
	}
	if _, err := required("request id", requestID); err != nil {
		return err
	}
	now := service.clock.Now()
	return service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "UPDATE trials SET status='active', version=version+1, updated_at=? WHERE id=? AND status IN ('draft','suspended') AND version=?", now.Format(time.RFC3339Nano), trialID, expectedVersion)
		if err != nil {
			return apperr.Wrap(apperr.CodeInternal, "activate trial", err)
		}
		if err := expectOne(result, "trial state or version changed"); err != nil {
			return err
		}
		auditID, err := ids.New("audit")
		if err != nil {
			return err
		}
		return audit.Insert(ctx, tx, audit.Event{ID: auditID, ActorID: principal.UserID, Action: "trial.activated", ObjectType: "trial", ObjectID: trialID, Result: "success", RequestID: requestID, Metadata: map[string]string{"expected_version": fmt.Sprint(expectedVersion)}, OccurredAt: now})
	})
}

func (service *Service) CreateSite(ctx context.Context, principal auth.Principal, input CreateSiteInput) (Site, error) {
	if err := requireRole(principal, auth.RoleTrialManager); err != nil {
		return Site{}, err
	}
	trialID, err := required("trial id", input.TrialID)
	if err != nil {
		return Site{}, err
	}
	code, err := required("site code", input.Code)
	if err != nil {
		return Site{}, err
	}
	name, err := required("site name", input.Name)
	if err != nil {
		return Site{}, err
	}
	timezone, err := required("timezone", input.Timezone)
	if err != nil {
		return Site{}, err
	}
	requestID, err := required("request id", input.RequestID)
	if err != nil {
		return Site{}, err
	}
	if input.Capacity < 1 {
		return Site{}, apperr.New(apperr.CodeInvalid, "site capacity must be positive")
	}
	if _, err := time.LoadLocation(timezone); err != nil {
		return Site{}, apperr.Wrap(apperr.CodeInvalid, "timezone is invalid", err)
	}
	id, _ := ids.New("site")
	now := service.clock.Now()
	site := Site{ID: id, TrialID: trialID, Code: code, Name: name, Timezone: timezone, Status: "pending", Capacity: input.Capacity, Version: 1, CreatedAt: now, UpdatedAt: now}
	err = service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		var trialStatus string
		if err := tx.QueryRowContext(ctx, "SELECT status FROM trials WHERE id=?", trialID).Scan(&trialStatus); errors.Is(err, sql.ErrNoRows) {
			return apperr.New(apperr.CodeNotFound, "trial was not found")
		} else if err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO sites(id, trial_id, code, name, timezone, status, capacity, created_at, updated_at) VALUES(?,?,?,?,?,'pending',?,?,?)", site.ID, site.TrialID, site.Code, site.Name, site.Timezone, site.Capacity, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
		if err != nil {
			return apperr.Wrap(apperr.CodeConflict, "site code already exists", err)
		}
		auditID, _ := ids.New("audit")
		return audit.Insert(ctx, tx, audit.Event{ID: auditID, ActorID: principal.UserID, Action: "site.created", ObjectType: "site", ObjectID: site.ID, Result: "success", RequestID: requestID, Metadata: map[string]string{"trial_status": trialStatus}, OccurredAt: now})
	})
	if err != nil {
		return Site{}, err
	}
	return site, nil
}

func (service *Service) ActivateSite(ctx context.Context, principal auth.Principal, siteID, requestID string, expectedVersion int64) error {
	if err := requireRole(principal, auth.RoleTrialManager); err != nil {
		return err
	}
	now := service.clock.Now()
	return service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		var trialStatus string
		err := tx.QueryRowContext(ctx, "SELECT t.status FROM sites s JOIN trials t ON t.id=s.trial_id WHERE s.id=?", siteID).Scan(&trialStatus)
		if errors.Is(err, sql.ErrNoRows) {
			return apperr.New(apperr.CodeNotFound, "site was not found")
		}
		if err != nil {
			return err
		}
		if trialStatus != "active" {
			return apperr.New(apperr.CodePrecondition, "parent trial must be active")
		}
		result, err := tx.ExecContext(ctx, "UPDATE sites SET status='active', version=version+1, updated_at=? WHERE id=? AND status IN ('pending','paused') AND version=?", now.Format(time.RFC3339Nano), siteID, expectedVersion)
		if err != nil {
			return err
		}
		if err := expectOne(result, "site state or version changed"); err != nil {
			return err
		}
		auditID, _ := ids.New("audit")
		return audit.Insert(ctx, tx, audit.Event{ID: auditID, ActorID: principal.UserID, Action: "site.activated", ObjectType: "site", ObjectID: siteID, Result: "success", RequestID: requestID, Metadata: nil, OccurredAt: now})
	})
}
