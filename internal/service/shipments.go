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

type Shipment struct {
	ID, TrialID, SiteID, Destination, Status, CarrierReference string
	Version                                                    int64
	CreatedAt, UpdatedAt                                       time.Time
}
type CreateShipmentInput struct {
	TrialID     string `json:"trial_id"`
	SiteID      string `json:"site_id"`
	Destination string `json:"destination"`
	RequestID   string `json:"-"`
}

func (service *Service) CreateShipment(ctx context.Context, principal auth.Principal, input CreateShipmentInput) (Shipment, error) {
	if err := requireRole(principal, auth.RoleTrialManager); err != nil {
		return Shipment{}, err
	}
	trialID, err := required("trial id", input.TrialID)
	if err != nil {
		return Shipment{}, err
	}
	siteID, err := required("site id", input.SiteID)
	if err != nil {
		return Shipment{}, err
	}
	destination, err := required("destination", input.Destination)
	if err != nil {
		return Shipment{}, err
	}
	requestID, err := required("request id", input.RequestID)
	if err != nil {
		return Shipment{}, err
	}
	id, _ := ids.New("shipment")
	now := service.clock.Now()
	result := Shipment{ID: id, TrialID: trialID, SiteID: siteID, Destination: destination, Status: "preparing", Version: 1, CreatedAt: now, UpdatedAt: now}
	err = service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		var siteStatus string
		err := tx.QueryRowContext(ctx, "SELECT status FROM sites WHERE id=? AND trial_id=?", siteID, trialID).Scan(&siteStatus)
		if errors.Is(err, sql.ErrNoRows) {
			return apperr.New(apperr.CodeNotFound, "site was not found")
		}
		if err != nil {
			return err
		}
		if siteStatus != "active" {
			return apperr.New(apperr.CodePrecondition, "site must be active")
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO shipments(id, trial_id, site_id, destination, status, created_at, updated_at) VALUES(?,?,?,?,'preparing',?,?)", id, trialID, siteID, destination, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
		if err != nil {
			return err
		}
		auditID, _ := ids.New("audit")
		return audit.Insert(ctx, tx, audit.Event{ID: auditID, ActorID: principal.UserID, Action: "shipment.created", ObjectType: "shipment", ObjectID: id, Result: "success", RequestID: requestID, Metadata: nil, OccurredAt: now})
	})
	if err != nil {
		return Shipment{}, err
	}
	return result, nil
}

func (service *Service) AddShipmentItem(ctx context.Context, principal auth.Principal, shipmentID, specimenID, requestID string) error {
	if err := requireRole(principal, auth.RoleTrialManager); err != nil {
		return err
	}
	now := service.clock.Now()
	return service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		var shipmentStatus, shipmentTrial string
		if err := tx.QueryRowContext(ctx, "SELECT status, trial_id FROM shipments WHERE id=?", shipmentID).Scan(&shipmentStatus, &shipmentTrial); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return apperr.New(apperr.CodeNotFound, "shipment was not found")
			}
			return err
		}
		if shipmentStatus != "preparing" {
			return apperr.New(apperr.CodePrecondition, "shipment is not preparing")
		}
		var specimenStatus, specimenTrial string
		if err := tx.QueryRowContext(ctx, "SELECT status, trial_id FROM specimens WHERE id=?", specimenID).Scan(&specimenStatus, &specimenTrial); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return apperr.New(apperr.CodeNotFound, "specimen was not found")
			}
			return err
		}
		if specimenTrial != shipmentTrial || specimenStatus != "available" {
			return apperr.New(apperr.CodePrecondition, "specimen is not eligible for shipment")
		}
		if _, err := tx.ExecContext(ctx, "INSERT INTO shipment_items(shipment_id, specimen_id, added_at) VALUES(?,?,?)", shipmentID, specimenID, now.Format(time.RFC3339Nano)); err != nil {
			return apperr.Wrap(apperr.CodeConflict, "specimen already belongs to a shipment", err)
		}
		return nil
	})
}

func (service *Service) SealShipment(ctx context.Context, principal auth.Principal, shipmentID, requestID string, expectedVersion int64) error {
	if err := requireRole(principal, auth.RoleTrialManager); err != nil {
		return err
	}
	now := service.clock.Now()
	auditID, _ := ids.New("audit")
	if err := audit.Record(ctx, service.database, audit.Event{ID: auditID, ActorID: principal.UserID, Action: "shipment.sealed", ObjectType: "shipment", ObjectID: shipmentID, Result: "success", RequestID: requestID, OccurredAt: now}); err != nil {
		return err
	}
	return service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		var itemCount int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM shipment_items WHERE shipment_id=?", shipmentID).Scan(&itemCount); err != nil {
			return err
		}
		if itemCount == 0 {
			return apperr.New(apperr.CodePrecondition, "shipment must contain a specimen")
		}
		result, err := tx.ExecContext(ctx, "UPDATE shipments SET status='sealed', sealed_at=?, version=version+1, updated_at=? WHERE id=? AND status='preparing' AND version=?", now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), shipmentID, expectedVersion)
		if err != nil {
			return err
		}
		if err := expectOne(result, "shipment state or version changed"); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, "SELECT specimen_id FROM shipment_items WHERE shipment_id=? ORDER BY specimen_id", shipmentID)
		if err != nil {
			return err
		}
		defer rows.Close()
		var specimenIDs []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				return err
			}
			specimenIDs = append(specimenIDs, id)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, specimenID := range specimenIDs {
			update, err := tx.ExecContext(ctx, "UPDATE specimens SET status='in_transit', current_custodian=?, version=version+1, updated_at=? WHERE id=? AND status='available'", shipmentID, now.Format(time.RFC3339Nano), specimenID)
			if err != nil {
				return err
			}
			if err := expectOne(update, "specimen custody changed while sealing"); err != nil {
				return err
			}
			var sequence int
			if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(sequence),0)+1 FROM custody_events WHERE specimen_id=?", specimenID).Scan(&sequence); err != nil {
				return err
			}
			custodyID, _ := ids.New("custody")
			if _, err := tx.ExecContext(ctx, "INSERT INTO custody_events(id,specimen_id,shipment_id,from_custodian,to_custodian,event_type,occurred_at,actor_id,request_id,sequence) VALUES(?,?,?,?,?,'sealed',?,?,?,?)", custodyID, specimenID, shipmentID, "site", shipmentID, now.Format(time.RFC3339Nano), principal.UserID, requestID, sequence); err != nil {
				return err
			}
		}
		return nil
	})
}

func (service *Service) DispatchShipment(ctx context.Context, principal auth.Principal, shipmentID, carrierReference, requestID string, expectedVersion int64) error {
	if err := requireRole(principal, auth.RoleTrialManager); err != nil {
		return err
	}
	if _, err := required("carrier reference", carrierReference); err != nil {
		return err
	}
	now := service.clock.Now()
	return service.database.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "UPDATE shipments SET status='dispatched', carrier_reference=?, dispatched_at=?, version=version+1, updated_at=? WHERE id=? AND status='sealed' AND version=?", carrierReference, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), shipmentID, expectedVersion)
		if err != nil {
			return err
		}
		if err := expectOne(result, "shipment must be sealed at the expected version"); err != nil {
			return err
		}
		jobID, _ := ids.New("job")
		_, err = tx.ExecContext(ctx, "INSERT INTO jobs(id,kind,aggregate_id,payload,status,max_attempts,available_at,created_at,updated_at) VALUES(?,'carrier_ack',?,?,'queued',5,?,?,?) ON CONFLICT(kind,aggregate_id) DO NOTHING", jobID, shipmentID, []byte(`{"shipment_id":"`+shipmentID+`"}`), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
		return err
	})
}
