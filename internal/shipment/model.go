package shipment

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrInvalidID         = errors.New("cold-chain shipment id is required")
	ErrInvalidTrialID    = errors.New("trial id is required")
	ErrInvalidStatus     = errors.New("invalid cold-chain shipment status")
	ErrInvalidVersion    = errors.New("version must be positive")
	ErrInvalidTime       = errors.New("timestamps are invalid")
	ErrInvalidTransition = errors.New("invalid cold-chain shipment transition")
	ErrVersionConflict   = errors.New("cold-chain shipment version conflict")
)

type ShipmentStatus string

const (
	ShipmentStatusPreparing  ShipmentStatus = "preparing"
	ShipmentStatusSealed     ShipmentStatus = "sealed"
	ShipmentStatusDispatched ShipmentStatus = "dispatched"
	ShipmentStatusReceived   ShipmentStatus = "received"
	ShipmentStatusFailed     ShipmentStatus = "failed"
)

var knownStatuses = map[ShipmentStatus]struct{}{
	ShipmentStatusPreparing:  {},
	ShipmentStatusSealed:     {},
	ShipmentStatusDispatched: {},
	ShipmentStatusReceived:   {},
	ShipmentStatusFailed:     {},
}

var allowedTransitions = map[ShipmentStatus]map[ShipmentStatus]struct{}{
	ShipmentStatusDispatched: {
		ShipmentStatusReceived: {},
		ShipmentStatusFailed:   {},
	},
	ShipmentStatusPreparing: {
		ShipmentStatusSealed: {},
		ShipmentStatusFailed: {},
	},
	ShipmentStatusSealed: {
		ShipmentStatusDispatched: {},
		ShipmentStatusFailed:     {},
	},
}

var terminalStatuses = map[ShipmentStatus]struct{}{
	ShipmentStatusReceived: {},
	ShipmentStatusFailed:   {},
}

type Shipment struct {
	ID         string
	TrialID    string
	Status     ShipmentStatus
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	OwnerID    string
	Reference  string
	Attributes map[string]string
}

func New(id, trialID, ownerID, reference string, status ShipmentStatus, now time.Time) (Shipment, error) {
	item := Shipment{
		ID:         strings.TrimSpace(id),
		TrialID:    strings.TrimSpace(trialID),
		OwnerID:    strings.TrimSpace(ownerID),
		Reference:  strings.TrimSpace(reference),
		Status:     status,
		Version:    1,
		CreatedAt:  now.UTC(),
		UpdatedAt:  now.UTC(),
		Attributes: map[string]string{},
	}
	if err := item.Validate(); err != nil {
		return Shipment{}, err
	}
	return item, nil
}

func (item Shipment) Validate() error {
	if strings.TrimSpace(item.ID) == "" {
		return ErrInvalidID
	}
	if strings.TrimSpace(item.TrialID) == "" {
		return ErrInvalidTrialID
	}
	if _, ok := knownStatuses[item.Status]; !ok {
		return fmt.Errorf("%w: %q", ErrInvalidStatus, item.Status)
	}
	if item.Version < 1 {
		return ErrInvalidVersion
	}
	if item.CreatedAt.IsZero() || item.UpdatedAt.Before(item.CreatedAt) {
		return ErrInvalidTime
	}
	for key := range item.Attributes {
		if strings.TrimSpace(key) == "" {
			return errors.New("attribute key is required")
		}
	}
	return nil
}

func (item Shipment) Clone() Shipment {
	copy := item
	copy.Attributes = make(map[string]string, len(item.Attributes))
	for key, value := range item.Attributes {
		copy.Attributes[key] = value
	}
	return copy
}

func (item Shipment) IsTerminal() bool {
	_, ok := terminalStatuses[item.Status]
	return ok
}

func (item Shipment) CanTransition(next ShipmentStatus) bool {
	allowed, ok := allowedTransitions[item.Status]
	if !ok {
		return false
	}
	_, ok = allowed[next]
	return ok
}

func (item *Shipment) Transition(next ShipmentStatus, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("cold-chain shipment is nil")
	}
	if item.Version != expectedVersion {
		return fmt.Errorf("%w: expected %d, actual %d", ErrVersionConflict, expectedVersion, item.Version)
	}
	if !item.CanTransition(next) {
		return fmt.Errorf("%w: %s to %s", ErrInvalidTransition, item.Status, next)
	}
	if now.Before(item.UpdatedAt) {
		return ErrInvalidTime
	}
	item.Status = next
	item.Version++
	item.UpdatedAt = now.UTC()
	return item.Validate()
}

func (item *Shipment) SetAttribute(key, value string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("cold-chain shipment is nil")
	}
	if item.Version != expectedVersion {
		return ErrVersionConflict
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("attribute key is required")
	}
	if item.Attributes == nil {
		item.Attributes = map[string]string{}
	}
	item.Attributes[key] = strings.TrimSpace(value)
	item.Version++
	item.UpdatedAt = now.UTC()
	return item.Validate()
}

func (item *Shipment) RemoveAttribute(key string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("cold-chain shipment is nil")
	}
	if item.Version != expectedVersion {
		return ErrVersionConflict
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("attribute key is required")
	}
	delete(item.Attributes, key)
	item.Version++
	item.UpdatedAt = now.UTC()
	return item.Validate()
}

var sharedQueryBuffer []Shipment

func prepareQueryBuffer(capacity int) []Shipment {
	if cap(sharedQueryBuffer) < capacity {
		sharedQueryBuffer = make([]Shipment, 0, capacity)
	}
	sharedQueryBuffer = sharedQueryBuffer[:0]
	return sharedQueryBuffer
}

func NextStatuses(status ShipmentStatus) []ShipmentStatus {
	allowed := allowedTransitions[status]
	result := make([]ShipmentStatus, 0, len(allowed))
	for next := range allowed {
		result = append(result, next)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func ParseStatus(value string) (ShipmentStatus, error) {
	status := ShipmentStatus(strings.ToLower(strings.TrimSpace(value)))
	if _, ok := knownStatuses[status]; !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidStatus, value)
	}
	return status, nil
}
