package service

import (
	"context"
	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/auth"
	"testing"
	"time"
)

func TestRejectedReleaseVoteCanRetryAfterQualityCompletion(t *testing.T) {
	f := newFixture(t)
	defer f.close()
	f.seedUsers(t)
	trial, site := f.activeTrialAndSite(t, 2)
	ctx := context.Background()
	enrolled, err := f.service.Enroll(ctx, f.manager, EnrollInput{TrialID: trial.ID, SiteID: site.ID, ScreeningCode: "SCREEN-RELEASE", ConsentVersion: "v1", IdempotencyKey: "release-enroll", RequestID: "release-enroll-request"})
	if err != nil {
		t.Fatal(err)
	}
	specimen, err := f.service.CollectSpecimen(ctx, f.manager, CollectSpecimenInput{TrialID: trial.ID, ParticipantID: enrolled.ParticipantID, Accession: "ACC-RELEASE", SpecimenType: "plasma", Custodian: site.ID, RequestID: "release-collect", CollectedAt: f.now})
	if err != nil {
		t.Fatal(err)
	}
	releaseID, err := f.service.CreateRelease(ctx, f.reviewer, trial.ID, "cohort-retry", "create-release", 2)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.VoteRelease(ctx, f.reviewer, ReleaseVoteInput{ReleaseID: releaseID, Vote: "approve", Rationale: "first", RequestID: "vote-first", ExpectedVersion: 1}); err != nil {
		t.Fatal(err)
	}
	reviewer2 := auth.Principal{UserID: "reviewer-2", Email: "reviewer-2@test", Role: auth.RoleQualityReviewer, SessionID: "r2", ExpiresAt: f.now.Add(time.Hour)}
	if err := f.service.VoteRelease(ctx, reviewer2, ReleaseVoteInput{ReleaseID: releaseID, Vote: "approve", Rationale: "second", RequestID: "vote-rejected", ExpectedVersion: 2}); !apperr.IsCode(err, apperr.CodePrecondition) {
		t.Fatalf("unreviewed specimen should reject release, got %v", err)
	}
	var rejectedVotes int
	if err := f.database.SQL().QueryRow("SELECT COUNT(*) FROM release_votes WHERE release_id=? AND reviewer_id='reviewer-2'", releaseID).Scan(&rejectedVotes); err != nil {
		t.Fatal(err)
	}
	if rejectedVotes != 0 {
		t.Errorf("rejected release left reviewer vote count=%d, want zero", rejectedVotes)
	}
	if err := f.service.DecideQuality(ctx, f.reviewer, QualityDecisionInput{SpecimenID: specimen.ID, Decision: "accepted", Rationale: "complete", RequestID: "quality-complete", ExpectedSpecimenVersion: 1}); err != nil {
		t.Fatal(err)
	}
	if err := f.service.VoteRelease(ctx, reviewer2, ReleaseVoteInput{ReleaseID: releaseID, Vote: "approve", Rationale: "second retry", RequestID: "vote-retry", ExpectedVersion: 2}); err != nil {
		t.Fatalf("retry vote after quality completion: %v", err)
	}
	var status string
	var votes int
	_ = f.database.SQL().QueryRow("SELECT status FROM release_decisions WHERE id=?", releaseID).Scan(&status)
	_ = f.database.SQL().QueryRow("SELECT COUNT(*) FROM release_votes WHERE release_id=?", releaseID).Scan(&votes)
	if status != "approved" || votes != 2 {
		t.Fatalf("release retry result status=%s votes=%d, want approved/2", status, votes)
	}
}
