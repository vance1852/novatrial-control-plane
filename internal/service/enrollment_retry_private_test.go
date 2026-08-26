package service

import (
	"context"
	"testing"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"github.com/vance1852/novatrial-control-plane/internal/idempotency"
)

func TestEnrollmentRetryAfterSiteCapacityRecoveryReleasesIdempotencyClaim(t *testing.T) {
	fixture := newFixture(t)
	defer fixture.close()
	fixture.seedUsers(t)
	trial, site := fixture.activeTrialAndSite(t, 2)
	ctx := context.Background()
	if _, err := fixture.database.SQL().Exec("UPDATE sites SET capacity=1 WHERE id=?", site.ID); err != nil {
		t.Fatalf("set initial site capacity: %v", err)
	}

	_, err := fixture.service.Enroll(ctx, fixture.manager, EnrollInput{
		TrialID:        trial.ID,
		SiteID:         site.ID,
		ScreeningCode:  "SCREEN-FILLED-SEAT",
		ConsentVersion: "v1",
		IdempotencyKey: "enroll-filled-seat",
		RequestID:      "request-filled-seat",
	})
	if err != nil {
		t.Fatalf("fill the site's initial seat: %v", err)
	}

	retryInput := EnrollInput{
		TrialID:        trial.ID,
		SiteID:         site.ID,
		ScreeningCode:  "SCREEN-RECOVERY",
		ConsentVersion: "v2",
		IdempotencyKey: "enroll-after-recovery",
		RequestID:      "request-after-recovery",
	}
	if _, err := fixture.service.Enroll(ctx, fixture.manager, retryInput); !apperr.IsCode(err, apperr.CodeConflict) {
		t.Fatalf("expected the full site to reject enrollment, got %v", err)
	}

	scope := idempotency.Scope(fixture.manager.UserID, "POST", "/api/enrollments")
	var failedClaimCount int
	if err := fixture.database.SQL().QueryRow(
		"SELECT COUNT(*) FROM idempotency_keys WHERE scope=? AND key=?",
		scope,
		retryInput.IdempotencyKey,
	).Scan(&failedClaimCount); err != nil {
		t.Fatal(err)
	}
	if failedClaimCount != 0 {
		t.Errorf("capacity rollback left %d durable idempotency claim(s), want none", failedClaimCount)
	}

	if _, err := fixture.database.SQL().Exec("UPDATE sites SET capacity=2 WHERE id=?", site.ID); err != nil {
		t.Fatalf("raise site capacity: %v", err)
	}
	created, err := fixture.service.Enroll(ctx, fixture.manager, retryInput)
	if err != nil {
		t.Fatalf("retry identical request after capacity recovery: %v", err)
	}
	replayed, err := fixture.service.Enroll(ctx, fixture.manager, retryInput)
	if err != nil {
		t.Fatalf("replay completed enrollment: %v", err)
	}
	if replayed.ParticipantID != created.ParticipantID || replayed.ConsentID != created.ConsentID {
		t.Fatalf("replay returned a different enrollment: created=%+v replayed=%+v", created, replayed)
	}

	for name, query := range map[string]string{
		"participants": "SELECT COUNT(*) FROM participants",
		"consents":     "SELECT COUNT(*) FROM consents",
		"audits":       "SELECT COUNT(*) FROM audit_events WHERE action='participant.enrolled'",
	} {
		var count int
		if err := fixture.database.SQL().QueryRow(query).Scan(&count); err != nil {
			t.Fatalf("count %s: %v", name, err)
		}
		if count != 2 {
			t.Errorf("%s count after retry and replay = %d, want 2", name, count)
		}
	}
}
