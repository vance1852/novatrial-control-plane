package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/audit"
	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"github.com/vance1852/novatrial-control-plane/internal/idempotency"
	"github.com/vance1852/novatrial-control-plane/internal/ids"
)

type EnrollInput struct {
	TrialID        string `json:"trial_id"`
	SiteID         string `json:"site_id"`
	ScreeningCode  string `json:"screening_code"`
	ConsentVersion string `json:"consent_version"`
	IdempotencyKey string `json:"-"`
	RequestID      string `json:"-"`
}
type Enrollment struct {
	ParticipantID, ConsentID, TrialID, SiteID, ScreeningCode string
	CreatedAt                                                time.Time
}

func (service *Service) Enroll(ctx context.Context, principal auth.Principal, input EnrollInput) (Enrollment, error) {
	if err := requireRole(principal, auth.RoleTrialManager); err != nil {
		return Enrollment{}, err
	}
	trialID, err := required("trial id", input.TrialID)
	if err != nil {
		return Enrollment{}, err
	}
	siteID, err := required("site id", input.SiteID)
	if err != nil {
		return Enrollment{}, err
	}
	screening, err := required("screening code", input.ScreeningCode)
	if err != nil {
		return Enrollment{}, err
	}
	consentVersion, err := required("consent version", input.ConsentVersion)
	if err != nil {
		return Enrollment{}, err
	}
	key, err := required("idempotency key", input.IdempotencyKey)
	if err != nil {
		return Enrollment{}, err
	}
	requestID, err := required("request id", input.RequestID)
	if err != nil {
		return Enrollment{}, err
	}
	now := service.clock.Now()
	participantID, _ := ids.New("participant")
	consentID, _ := ids.New("consent")
	owner, _ := ids.New("operation")
	requestBody, _ := json.Marshal(input)
	scope := idempotency.Scope(principal.UserID, "POST", "/api/enrollments")
	hash := idempotency.RequestHash(requestBody)
	result := Enrollment{ParticipantID: participantID, ConsentID: consentID, TrialID: trialID, SiteID: siteID, ScreeningCode: screening, CreatedAt: now}
	replay, err := idempotency.Claim(ctx, service.database.SQL(), scope, key, hash, owner, now, time.Minute)
	if err != nil {
		if errors.Is(err, idempotency.ErrRequestMismatch) {
			return Enrollment{}, apperr.Wrap(apperr.CodeConflict, "idempotency key request mismatch", err)
		}
		return Enrollment{}, apperr.Wrap(apperr.CodeConflict, "idempotent enrollment is busy", err)
	}
	if replay.Found {
		if err := json.Unmarshal(replay.Body, &result); err != nil {
			return Enrollment{}, err
		}
		return result, nil
	}
	err = service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		trialUpdate, err := tx.ExecContext(ctx, "UPDATE trials SET enrolled_count=enrolled_count+1, version=version+1, updated_at=? WHERE id=? AND status='active' AND enrolled_count < enrollment_limit", now.Format(time.RFC3339Nano), trialID)
		if err != nil {
			return err
		}
		if err := expectOne(trialUpdate, "trial is inactive or at capacity"); err != nil {
			return err
		}
		siteUpdate, err := tx.ExecContext(ctx, "UPDATE sites SET enrolled_count=enrolled_count+1, version=version+1, updated_at=? WHERE id=? AND trial_id=? AND status='active' AND enrolled_count < capacity", now.Format(time.RFC3339Nano), siteID, trialID)
		if err != nil {
			return err
		}
		if err := expectOne(siteUpdate, "site is inactive or at capacity"); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO participants(id, trial_id, site_id, screening_code, status, created_at, updated_at) VALUES(?,?,?,?,'enrolled',?,?)", participantID, trialID, siteID, screening, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
		if err != nil {
			return apperr.Wrap(apperr.CodeConflict, "participant already exists", err)
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO consents(id, participant_id, document_version, status, signed_at, created_at, updated_at) VALUES(?,?,?,'signed',?,?,?)", consentID, participantID, consentVersion, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
		if err != nil {
			return err
		}
		auditID, _ := ids.New("audit")
		if err := audit.Insert(ctx, tx, audit.Event{ID: auditID, ActorID: principal.UserID, Action: "participant.enrolled", ObjectType: "participant", ObjectID: participantID, Result: "success", RequestID: requestID, Metadata: map[string]string{"site_id": siteID}, OccurredAt: now}); err != nil {
			return err
		}
		body, _ := json.Marshal(result)
		return idempotency.Complete(ctx, tx, scope, key, owner, 201, body, now)
	})
	if err != nil {
		return Enrollment{}, contextCause(ctx, err)
	}
	return result, nil
}
