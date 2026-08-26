package service

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"github.com/vance1852/novatrial-control-plane/internal/clock"
	"github.com/vance1852/novatrial-control-plane/internal/database"
)

type fixture struct {
	service           *Service
	database          *database.Database
	manager, reviewer auth.Principal
	now               time.Time
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
	svc, err := New(db, clock.NewFixed(now))
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{service: svc, database: db, manager: auth.Principal{UserID: "manager", Email: "manager@test", Role: auth.RoleTrialManager, SessionID: "m", ExpiresAt: now.Add(time.Hour)}, reviewer: auth.Principal{UserID: "reviewer", Email: "reviewer@test", Role: auth.RoleQualityReviewer, SessionID: "r", ExpiresAt: now.Add(time.Hour)}, now: now}
}
func (fixture *fixture) close() { fixture.database.Close() }
func (fixture *fixture) seedUsers(t *testing.T) {
	t.Helper()
	for _, value := range []struct{ id, role string }{{"manager", "trial_manager"}, {"reviewer", "quality_reviewer"}, {"reviewer-2", "quality_reviewer"}} {
		_, err := fixture.database.SQL().Exec("INSERT INTO users(id,email,password_hash,role,active,created_at,updated_at) VALUES(?,?,?,?,1,?,?)", value.id, value.id+"@test", "hash", value.role, fixture.now.Format(time.RFC3339Nano), fixture.now.Format(time.RFC3339Nano))
		if err != nil {
			t.Fatal(err)
		}
	}
}
func (fixture *fixture) activeTrialAndSite(t *testing.T, capacity int) (Trial, Site) {
	t.Helper()
	ctx := context.Background()
	trial, err := fixture.service.CreateTrial(ctx, fixture.manager, CreateTrialInput{Code: "NOVA-1", Title: "Dose escalation", EnrollmentLimit: capacity, RequestID: "req-trial"})
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.ActivateTrial(ctx, fixture.manager, trial.ID, "req-activate", 1); err != nil {
		t.Fatal(err)
	}
	site, err := fixture.service.CreateSite(ctx, fixture.manager, CreateSiteInput{TrialID: trial.ID, Code: "SITE-1", Name: "Central Research Unit", Timezone: "UTC", Capacity: capacity, RequestID: "req-site"})
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.ActivateSite(ctx, fixture.manager, site.ID, "req-site-active", 1); err != nil {
		t.Fatal(err)
	}
	return trial, site
}
func TestEnrollmentIsAtomicIdempotentAndCapacitySafe(t *testing.T) {
	fixture := newFixture(t)
	defer fixture.close()
	fixture.seedUsers(t)
	trial, site := fixture.activeTrialAndSite(t, 1)
	ctx := context.Background()
	input := EnrollInput{TrialID: trial.ID, SiteID: site.ID, ScreeningCode: "SCREEN-1", ConsentVersion: "v1", IdempotencyKey: "enroll-1", RequestID: "req-enroll"}
	first, err := fixture.service.Enroll(ctx, fixture.manager, input)
	if err != nil {
		t.Fatal(err)
	}
	replay, err := fixture.service.Enroll(ctx, fixture.manager, input)
	if err != nil {
		t.Fatal(err)
	}
	if replay.ParticipantID != first.ParticipantID {
		t.Fatalf("idempotent replay changed participant: %+v %+v", first, replay)
	}
	input.IdempotencyKey = "enroll-2"
	input.ScreeningCode = "SCREEN-2"
	if _, err := fixture.service.Enroll(ctx, fixture.manager, input); !apperr.IsCode(err, apperr.CodeConflict) {
		t.Fatalf("expected capacity conflict, got %v", err)
	}
	var participants, consents, audits int
	fixture.database.SQL().QueryRow("SELECT COUNT(*) FROM participants").Scan(&participants)
	fixture.database.SQL().QueryRow("SELECT COUNT(*) FROM consents").Scan(&consents)
	fixture.database.SQL().QueryRow("SELECT COUNT(*) FROM audit_events WHERE action='participant.enrolled'").Scan(&audits)
	if participants != 1 || consents != 1 || audits != 1 {
		t.Fatalf("partial enrollment state: participants=%d consents=%d audits=%d", participants, consents, audits)
	}
}
func TestConcurrentEnrollmentDoesNotExceedCapacity(t *testing.T) {
	fixture := newFixture(t)
	defer fixture.close()
	fixture.seedUsers(t)
	trial, site := fixture.activeTrialAndSite(t, 1)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for index := 0; index < 2; index++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			_, err := fixture.service.Enroll(context.Background(), fixture.manager, EnrollInput{TrialID: trial.ID, SiteID: site.ID, ScreeningCode: fmt.Sprintf("SCREEN-%d", index), ConsentVersion: "v1", IdempotencyKey: fmt.Sprintf("key-%d", index), RequestID: fmt.Sprintf("request-%d", index)})
			results <- err
		}(index)
	}
	close(start)
	wg.Wait()
	close(results)
	success, conflict := 0, 0
	for err := range results {
		if err == nil {
			success++
		} else if apperr.IsCode(err, apperr.CodeConflict) {
			conflict++
		} else {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("expected one success and one conflict: %d %d", success, conflict)
	}
}
func TestSpecimenShipmentAndQualityWorkflow(t *testing.T) {
	fixture := newFixture(t)
	defer fixture.close()
	fixture.seedUsers(t)
	trial, site := fixture.activeTrialAndSite(t, 2)
	enrollment, err := fixture.service.Enroll(context.Background(), fixture.manager, EnrollInput{TrialID: trial.ID, SiteID: site.ID, ScreeningCode: "SCREEN-1", ConsentVersion: "v1", IdempotencyKey: "key", RequestID: "enroll"})
	if err != nil {
		t.Fatal(err)
	}
	specimen, err := fixture.service.CollectSpecimen(context.Background(), fixture.manager, CollectSpecimenInput{TrialID: trial.ID, ParticipantID: enrollment.ParticipantID, Accession: "ACC-1", SpecimenType: "plasma", Custodian: site.ID, RequestID: "collect", CollectedAt: fixture.now})
	if err != nil {
		t.Fatal(err)
	}
	shipment, err := fixture.service.CreateShipment(context.Background(), fixture.manager, CreateShipmentInput{TrialID: trial.ID, SiteID: site.ID, Destination: "central-lab", RequestID: "ship"})
	if err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.AddShipmentItem(context.Background(), fixture.manager, shipment.ID, specimen.ID, "add"); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.SealShipment(context.Background(), fixture.manager, shipment.ID, "seal", 1); err != nil {
		t.Fatal(err)
	}
	var status, custodian string
	var version int64
	if err := fixture.database.SQL().QueryRow("SELECT status,current_custodian,version FROM specimens WHERE id=?", specimen.ID).Scan(&status, &custodian, &version); err != nil {
		t.Fatal(err)
	}
	if status != "in_transit" || custodian != shipment.ID {
		t.Fatalf("custody not transferred: %s %s", status, custodian)
	}
	if err := fixture.service.DecideQuality(context.Background(), fixture.reviewer, QualityDecisionInput{SpecimenID: specimen.ID, Decision: "accepted", Rationale: "validated", RequestID: "quality", ExpectedSpecimenVersion: version}); !apperr.IsCode(err, apperr.CodePrecondition) {
		t.Fatalf("in-transit specimen should not be reviewable: %v", err)
	}
}

func TestReleaseVoteRetryAfterPreconditionFailure(t *testing.T) {
	fixture := newFixture(t)
	defer fixture.close()
	fixture.seedUsers(t)
	trial, site := fixture.activeTrialAndSite(t, 2)
	ctx := context.Background()
	enrollment, err := fixture.service.Enroll(ctx, fixture.manager, EnrollInput{TrialID: trial.ID, SiteID: site.ID, ScreeningCode: "SCREEN-1", ConsentVersion: "v1", IdempotencyKey: "key", RequestID: "enroll"})
	if err != nil {
		t.Fatal(err)
	}
	specimen, err := fixture.service.CollectSpecimen(ctx, fixture.manager, CollectSpecimenInput{TrialID: trial.ID, ParticipantID: enrollment.ParticipantID, Accession: "ACC-1", SpecimenType: "plasma", Custodian: site.ID, RequestID: "collect", CollectedAt: fixture.now})
	if err != nil {
		t.Fatal(err)
	}
	releaseID, err := fixture.service.CreateRelease(ctx, fixture.reviewer, trial.ID, "cohort-1", "create-release", 2)
	if err != nil {
		t.Fatal(err)
	}
	reviewerTwo := auth.Principal{UserID: "reviewer-2", Email: "reviewer-2@test", Role: auth.RoleQualityReviewer, SessionID: "r2", ExpiresAt: fixture.now.Add(time.Hour)}
	if err := fixture.service.VoteRelease(ctx, fixture.reviewer, ReleaseVoteInput{ReleaseID: releaseID, Vote: "approve", Rationale: "looks good", RequestID: "vote-1", ExpectedVersion: 1}); err != nil {
		t.Fatalf("first reviewer approve: %v", err)
	}
	// Specimen has no terminal quality decision yet, so the second approval must
	// be rejected by the precondition without leaving a vote behind.
	if err := fixture.service.VoteRelease(ctx, reviewerTwo, ReleaseVoteInput{ReleaseID: releaseID, Vote: "approve", Rationale: "looks good", RequestID: "vote-2", ExpectedVersion: 2}); !apperr.IsCode(err, apperr.CodePrecondition) {
		t.Fatalf("expected precondition failure while specimens are unresolved: %v", err)
	}
	var votes int
	fixture.database.SQL().QueryRow("SELECT COUNT(*) FROM release_votes WHERE release_id=? AND reviewer_id=?", releaseID, reviewerTwo.UserID).Scan(&votes)
	if votes != 0 {
		t.Fatalf("failed approval left a vote behind: %d", votes)
	}
	// Complete the outstanding specimen quality decision, then retry the same
	// reviewer's approval: it must succeed now that the precondition is restored.
	if err := fixture.service.DecideQuality(ctx, fixture.reviewer, QualityDecisionInput{SpecimenID: specimen.ID, Decision: "accepted", Rationale: "validated", RequestID: "quality", ExpectedSpecimenVersion: specimen.Version}); err != nil {
		t.Fatal(err)
	}
	if err := fixture.service.VoteRelease(ctx, reviewerTwo, ReleaseVoteInput{ReleaseID: releaseID, Vote: "approve", Rationale: "looks good", RequestID: "vote-2-retry", ExpectedVersion: 2}); err != nil {
		t.Fatalf("retry after precondition restored failed: %v", err)
	}
	var status string
	fixture.database.SQL().QueryRow("SELECT status FROM release_decisions WHERE id=?", releaseID).Scan(&status)
	if status != "approved" {
		t.Fatalf("expected release approved after retry, got %q", status)
	}
}
