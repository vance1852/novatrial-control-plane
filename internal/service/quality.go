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

type QualityDecisionInput struct {
	SpecimenID              string `json:"specimen_id"`
	Decision                string `json:"decision"`
	Rationale               string `json:"rationale"`
	RequestID               string `json:"-"`
	ExpectedSpecimenVersion int64  `json:"expected_specimen_version"`
}
type ReleaseVoteInput struct {
	ReleaseID       string `json:"-"`
	Vote            string `json:"vote"`
	Rationale       string `json:"rationale"`
	RequestID       string `json:"-"`
	ExpectedVersion int64  `json:"expected_version"`
}

func (service *Service) DecideQuality(ctx context.Context, principal auth.Principal, input QualityDecisionInput) error {
	if err := requireRole(principal, auth.RoleQualityReviewer); err != nil {
		return err
	}
	if input.Decision != "accepted" && input.Decision != "rejected" {
		return apperr.New(apperr.CodeInvalid, "quality decision is invalid")
	}
	if _, err := required("rationale", input.Rationale); err != nil {
		return err
	}
	now := service.clock.Now()
	return service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		var status string
		var version int64
		if err := tx.QueryRowContext(ctx, "SELECT status, version FROM specimens WHERE id=?", input.SpecimenID).Scan(&status, &version); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return apperr.New(apperr.CodeNotFound, "specimen was not found")
			}
			return err
		}
		if status != "received" && status != "quarantined" && status != "available" {
			return apperr.New(apperr.CodePrecondition, "specimen custody is not reviewable")
		}
		if version != input.ExpectedSpecimenVersion {
			return apperr.New(apperr.CodeConflict, "specimen version changed")
		}
		reviewID, _ := ids.New("review")
		_, err := tx.ExecContext(ctx, "INSERT INTO quality_reviews(id,specimen_id,reviewer_id,decision,rationale,specimen_version,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?)", reviewID, input.SpecimenID, principal.UserID, input.Decision, input.Rationale, version, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
		if err != nil {
			return err
		}
		newStatus := "available"
		if input.Decision == "rejected" {
			newStatus = "quarantined"
		}
		result, err := tx.ExecContext(ctx, "UPDATE specimens SET status=?, version=version+1, updated_at=? WHERE id=? AND version=?", newStatus, now.Format(time.RFC3339Nano), input.SpecimenID, version)
		if err != nil {
			return err
		}
		if err := expectOne(result, "specimen changed during quality review"); err != nil {
			return err
		}
		auditID, _ := ids.New("audit")
		return audit.Insert(ctx, tx, audit.Event{ID: auditID, ActorID: principal.UserID, Action: "quality." + input.Decision, ObjectType: "specimen", ObjectID: input.SpecimenID, Result: "success", RequestID: input.RequestID, Metadata: map[string]string{"review_id": reviewID}, OccurredAt: now})
	})
}

func (service *Service) CreateRelease(ctx context.Context, principal auth.Principal, trialID, cohortKey, requestID string, requiredVotes int) (string, error) {
	if err := requireRole(principal, auth.RoleQualityReviewer); err != nil {
		return "", err
	}
	if requiredVotes < 2 {
		return "", apperr.New(apperr.CodeInvalid, "release requires at least two reviewers")
	}
	id, _ := ids.New("release")
	now := service.clock.Now()
	_, err := service.database.SQL().ExecContext(ctx, "INSERT INTO release_decisions(id,trial_id,cohort_key,status,required_votes,created_at,updated_at) VALUES(?,?,?,'pending',?,?,?)", id, trialID, cohortKey, requiredVotes, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		return "", apperr.Wrap(apperr.CodeConflict, "release already exists", err)
	}
	return id, nil
}

func (service *Service) VoteRelease(ctx context.Context, principal auth.Principal, input ReleaseVoteInput) error {
	if err := requireRole(principal, auth.RoleQualityReviewer); err != nil {
		return err
	}
	if input.Vote != "approve" && input.Vote != "block" {
		return apperr.New(apperr.CodeInvalid, "release vote is invalid")
	}
	now := service.clock.Now()
	return service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		var trialID, status string
		var requiredVotes int
		var version int64
		err := tx.QueryRowContext(ctx, "SELECT trial_id,status,required_votes,version FROM release_decisions WHERE id=?", input.ReleaseID).Scan(&trialID, &status, &requiredVotes, &version)
		if errors.Is(err, sql.ErrNoRows) {
			return apperr.New(apperr.CodeNotFound, "release was not found")
		}
		if err != nil {
			return err
		}
		if status != "pending" || version != input.ExpectedVersion {
			return apperr.New(apperr.CodeConflict, "release state or version changed")
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO release_votes(release_id,reviewer_id,vote,rationale,created_at) VALUES(?,?,?,?,?)", input.ReleaseID, principal.UserID, input.Vote, input.Rationale, now.Format(time.RFC3339Nano)); err != nil {
			return apperr.Wrap(apperr.CodeConflict, "reviewer already voted", err)
		}
		var approvals, blocks int
		if err := tx.QueryRowContext(ctx, "SELECT SUM(CASE WHEN vote='approve' THEN 1 ELSE 0 END), SUM(CASE WHEN vote='block' THEN 1 ELSE 0 END) FROM release_votes WHERE release_id=?", input.ReleaseID).Scan(&approvals, &blocks); err != nil {
			return err
		}
		next := "pending"
		if blocks > 0 {
			next = "blocked"
		} else if approvals >= requiredVotes {
			var unresolved int
			if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM specimens s LEFT JOIN quality_reviews q ON q.specimen_id=s.id WHERE s.trial_id=? AND (q.id IS NULL OR q.decision='pending')", trialID).Scan(&unresolved); err != nil {
				return err
			}
			if unresolved > 0 {
				return apperr.New(apperr.CodePrecondition, "all specimens require a terminal quality decision")
			}
			next = "approved"
		}
		result, err := tx.ExecContext(ctx, "UPDATE release_decisions SET status=?,version=version+1,updated_at=? WHERE id=? AND version=?", next, now.Format(time.RFC3339Nano), input.ReleaseID, version)
		if err != nil {
			return err
		}
		if err := expectOne(result, "release changed while voting"); err != nil {
			return err
		}
		auditID, _ := ids.New("audit")
		return audit.Insert(ctx, tx, audit.Event{ID: auditID, ActorID: principal.UserID, Action: "release.vote", ObjectType: "release", ObjectID: input.ReleaseID, Result: "success", RequestID: input.RequestID, Metadata: map[string]string{"vote": input.Vote, "status": next}, OccurredAt: now})
	})
}
