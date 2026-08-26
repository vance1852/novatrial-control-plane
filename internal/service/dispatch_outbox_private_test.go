package service

import (
	"context"
	"testing"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
)

func TestRejectedShipmentDispatchDoesNotPublishCarrierJob(t *testing.T) {
	fixture := newFixture(t)
	defer fixture.close()
	fixture.seedUsers(t)
	trial, site := fixture.activeTrialAndSite(t, 2)
	ctx := context.Background()

	enrollment, err := fixture.service.Enroll(ctx, fixture.manager, EnrollInput{
		TrialID: trial.ID, SiteID: site.ID, ScreeningCode: "SCREEN-DISPATCH",
		ConsentVersion: "v1", IdempotencyKey: "dispatch-enrollment", RequestID: "dispatch-enrollment-request",
	})
	if err != nil {
		t.Fatalf("enroll participant: %v", err)
	}
	specimen, err := fixture.service.CollectSpecimen(ctx, fixture.manager, CollectSpecimenInput{
		TrialID: trial.ID, ParticipantID: enrollment.ParticipantID, Accession: "ACC-DISPATCH",
		SpecimenType: "plasma", Custodian: site.ID, RequestID: "collect-dispatch", CollectedAt: fixture.now,
	})
	if err != nil {
		t.Fatalf("collect specimen: %v", err)
	}
	shipment, err := fixture.service.CreateShipment(ctx, fixture.manager, CreateShipmentInput{
		TrialID: trial.ID, SiteID: site.ID, Destination: "central-lab", RequestID: "create-dispatch",
	})
	if err != nil {
		t.Fatalf("create shipment: %v", err)
	}
	if err := fixture.service.AddShipmentItem(ctx, fixture.manager, shipment.ID, specimen.ID, "add-dispatch"); err != nil {
		t.Fatalf("add shipment item: %v", err)
	}
	if err := fixture.service.SealShipment(ctx, fixture.manager, shipment.ID, "seal-dispatch", 1); err != nil {
		t.Fatalf("seal shipment: %v", err)
	}

	if err := fixture.service.DispatchShipment(ctx, fixture.manager, shipment.ID, "CARRIER-STALE", "dispatch-stale", 1); !apperr.IsCode(err, apperr.CodeConflict) {
		t.Fatalf("stale shipment version should conflict, got %v", err)
	}
	var status string
	if err := fixture.database.SQL().QueryRow("SELECT status FROM shipments WHERE id=?", shipment.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "sealed" {
		t.Errorf("rejected dispatch changed shipment status to %s, want sealed", status)
	}
	var rejectedJobs int
	if err := fixture.database.SQL().QueryRow(
		"SELECT COUNT(*) FROM jobs WHERE kind='carrier_ack' AND aggregate_id=?", shipment.ID,
	).Scan(&rejectedJobs); err != nil {
		t.Fatal(err)
	}
	if rejectedJobs != 0 {
		t.Errorf("rejected dispatch published %d carrier acknowledgement job(s), want none", rejectedJobs)
	}

	if err := fixture.service.DispatchShipment(ctx, fixture.manager, shipment.ID, "CARRIER-VALID", "dispatch-valid", 2); err != nil {
		t.Fatalf("dispatch with current version: %v", err)
	}
	var queuedJobs int
	if err := fixture.database.SQL().QueryRow(
		"SELECT COUNT(*) FROM jobs WHERE kind='carrier_ack' AND aggregate_id=? AND status='queued'", shipment.ID,
	).Scan(&queuedJobs); err != nil {
		t.Fatal(err)
	}
	if err := fixture.database.SQL().QueryRow("SELECT status FROM shipments WHERE id=?", shipment.ID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "dispatched" || queuedJobs != 1 {
		t.Fatalf("valid dispatch state is not atomic: status=%s queued_jobs=%d", status, queuedJobs)
	}
}
