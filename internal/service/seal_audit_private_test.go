package service

import (
	"context"
	"github.com/vance1852/novatrial-control-plane/internal/apperr"
	"testing"
)

func TestRejectedShipmentSealDoesNotRecordSuccessAudit(t *testing.T) {
	f := newFixture(t)
	defer f.close()
	f.seedUsers(t)
	trial, site := f.activeTrialAndSite(t, 2)
	ctx := context.Background()
	e, err := f.service.Enroll(ctx, f.manager, EnrollInput{TrialID: trial.ID, SiteID: site.ID, ScreeningCode: "SCREEN-SEAL-AUDIT", ConsentVersion: "v1", IdempotencyKey: "seal-audit-enroll", RequestID: "seal-audit-enroll-request"})
	if err != nil {
		t.Fatal(err)
	}
	sp, err := f.service.CollectSpecimen(ctx, f.manager, CollectSpecimenInput{TrialID: trial.ID, ParticipantID: e.ParticipantID, Accession: "ACC-SEAL-AUDIT", SpecimenType: "plasma", Custodian: site.ID, RequestID: "seal-audit-collect", CollectedAt: f.now})
	if err != nil {
		t.Fatal(err)
	}
	sh, err := f.service.CreateShipment(ctx, f.manager, CreateShipmentInput{TrialID: trial.ID, SiteID: site.ID, Destination: "central-lab", RequestID: "seal-audit-create"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.service.AddShipmentItem(ctx, f.manager, sh.ID, sp.ID, "seal-audit-add"); err != nil {
		t.Fatal(err)
	}
	if err := f.service.SealShipment(ctx, f.manager, sh.ID, "seal-audit-stale", 99); !apperr.IsCode(err, apperr.CodeConflict) {
		t.Fatalf("stale seal returned %v", err)
	}
	var shipmentStatus, specimenStatus string
	_ = f.database.SQL().QueryRow("SELECT status FROM shipments WHERE id=?", sh.ID).Scan(&shipmentStatus)
	_ = f.database.SQL().QueryRow("SELECT status FROM specimens WHERE id=?", sp.ID).Scan(&specimenStatus)
	var audits int
	_ = f.database.SQL().QueryRow("SELECT COUNT(*) FROM audit_events WHERE object_id=? AND action='shipment.sealed'", sh.ID).Scan(&audits)
	if shipmentStatus != "preparing" || specimenStatus != "available" || audits != 0 {
		t.Fatalf("rejected seal state shipment=%s specimen=%s audits=%d", shipmentStatus, specimenStatus, audits)
	}
}
