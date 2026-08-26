package service

import (
	"context"
	"errors"
	"testing"
)

func TestCancelledSpecimenCollectionDoesNotCommit(t *testing.T) {
	fixture := newFixture(t)
	defer fixture.close()
	fixture.seedUsers(t)
	trial, site := fixture.activeTrialAndSite(t, 2)
	enrollment, err := fixture.service.Enroll(context.Background(), fixture.manager, EnrollInput{TrialID: trial.ID, SiteID: site.ID, ScreeningCode: "SCREEN-CANCEL", ConsentVersion: "v1", IdempotencyKey: "cancel-enrollment", RequestID: "cancel-enrollment-request"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = fixture.service.CollectSpecimen(ctx, fixture.manager, CollectSpecimenInput{TrialID: trial.ID, ParticipantID: enrollment.ParticipantID, Accession: "ACC-CANCELLED", SpecimenType: "plasma", Custodian: site.ID, RequestID: "cancelled-collection", CollectedAt: fixture.now})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled collection returned %v, want context canceled", err)
	}
	for name, query := range map[string]string{"specimens": "SELECT COUNT(*) FROM specimens WHERE accession='ACC-CANCELLED'", "custody": "SELECT COUNT(*) FROM custody_events WHERE request_id='cancelled-collection'", "audits": "SELECT COUNT(*) FROM audit_events WHERE request_id='cancelled-collection' AND action='specimen.collected'"} {
		var count int
		if err := fixture.database.SQL().QueryRow(query).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Errorf("cancelled collection persisted %s count=%d, want zero", name, count)
		}
	}
}
