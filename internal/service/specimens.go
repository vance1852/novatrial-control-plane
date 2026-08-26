package service

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/audit"
	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"github.com/vance1852/novatrial-control-plane/internal/ids"
)

type CollectSpecimenInput struct {
	TrialID       string    `json:"trial_id"`
	ParticipantID string    `json:"participant_id"`
	Accession     string    `json:"accession"`
	SpecimenType  string    `json:"specimen_type"`
	Custodian     string    `json:"custodian"`
	RequestID     string    `json:"-"`
	CollectedAt   time.Time `json:"collected_at"`
}
type Specimen struct {
	ID, TrialID, ParticipantID, Accession, SpecimenType, Status, CurrentCustodian string
	Version                                                                       int64
	CollectedAt, CreatedAt, UpdatedAt                                             time.Time
}

func (service *Service) CollectSpecimen(ctx context.Context, principal auth.Principal, input CollectSpecimenInput) (Specimen, error) {
	if err := requireRole(principal, auth.RoleTrialManager); err != nil {
		return Specimen{}, err
	}
	trialID, err := required("trial id", input.TrialID)
	if err != nil {
		return Specimen{}, err
	}
	participantID, err := required("participant id", input.ParticipantID)
	if err != nil {
		return Specimen{}, err
	}
	accession, err := required("accession", input.Accession)
	if err != nil {
		return Specimen{}, err
	}
	typeName, err := required("specimen type", input.SpecimenType)
	if err != nil {
		return Specimen{}, err
	}
	custodian, err := required("custodian", input.Custodian)
	if err != nil {
		return Specimen{}, err
	}
	requestID, err := required("request id", input.RequestID)
	if err != nil {
		return Specimen{}, err
	}
	now := service.clock.Now()
	if input.CollectedAt.IsZero() {
		input.CollectedAt = now
	}
	if input.CollectedAt.After(now.Add(time.Minute)) {
		return Specimen{}, apperr.New(apperr.CodeInvalid, "collection time cannot be in the future")
	}
	id, _ := ids.New("specimen")
	specimen := Specimen{ID: id, TrialID: trialID, ParticipantID: participantID, Accession: accession, SpecimenType: typeName, Status: "available", CurrentCustodian: custodian, Version: 1, CollectedAt: input.CollectedAt, CreatedAt: now, UpdatedAt: now}
	err = service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		var participantStatus string
		var consentCount int
		err := tx.QueryRowContext(ctx, "SELECT status FROM participants WHERE id=? AND trial_id=?", participantID, trialID).Scan(&participantStatus)
		if errors.Is(err, sql.ErrNoRows) {
			return apperr.New(apperr.CodeNotFound, "participant was not found")
		}
		if err != nil {
			return err
		}
		if participantStatus != "enrolled" {
			return apperr.New(apperr.CodePrecondition, "participant is not enrolled")
		}
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM consents WHERE participant_id=? AND status='signed' AND signed_at <= ?", participantID, input.CollectedAt.UTC().Format(time.RFC3339Nano)).Scan(&consentCount); err != nil {
			return err
		}
		if consentCount == 0 {
			return apperr.New(apperr.CodePrecondition, "active consent is required at collection time")
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO specimens(id, trial_id, participant_id, accession, specimen_type, status, current_custodian, collected_at, created_at, updated_at) VALUES(?,?,?,?,?,'available',?,?,?,?)", id, trialID, participantID, accession, typeName, custodian, input.CollectedAt.UTC().Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
		if err != nil {
			return apperr.Wrap(apperr.CodeConflict, "accession already exists", err)
		}
		custodyID, _ := ids.New("custody")
		_, err = tx.ExecContext(ctx, "INSERT INTO custody_events(id, specimen_id, from_custodian, to_custodian, event_type, occurred_at, actor_id, request_id, sequence) VALUES(?,?, '', ?, 'collected', ?, ?, ?, 1)", custodyID, id, custodian, now.Format(time.RFC3339Nano), principal.UserID, requestID)
		if err != nil {
			return err
		}
		auditID, _ := ids.New("audit")
		return audit.Insert(ctx, tx, audit.Event{ID: auditID, ActorID: principal.UserID, Action: "specimen.collected", ObjectType: "specimen", ObjectID: id, Result: "success", RequestID: requestID, Metadata: map[string]string{"accession": accession}, OccurredAt: now})
	})
	if err != nil {
		return Specimen{}, contextCause(ctx, err)
	}
	return specimen, nil
}
