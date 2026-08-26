package specimen

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrInvalidID         = errors.New("biological specimen id is required")
	ErrInvalidTrialID    = errors.New("trial id is required")
	ErrInvalidStatus     = errors.New("invalid biological specimen status")
	ErrInvalidVersion    = errors.New("version must be positive")
	ErrInvalidTime       = errors.New("timestamps are invalid")
	ErrInvalidTransition = errors.New("invalid biological specimen transition")
	ErrVersionConflict   = errors.New("biological specimen version conflict")
)

type SpecimenStatus string

const (
	SpecimenStatusCollected   SpecimenStatus = "collected"
	SpecimenStatusQuarantined SpecimenStatus = "quarantined"
	SpecimenStatusAvailable   SpecimenStatus = "available"
	SpecimenStatusInTransit   SpecimenStatus = "in_transit"
	SpecimenStatusReceived    SpecimenStatus = "received"
	SpecimenStatusConsumed    SpecimenStatus = "consumed"
)

var knownStatuses = map[SpecimenStatus]struct{}{
	SpecimenStatusCollected:   {},
	SpecimenStatusQuarantined: {},
	SpecimenStatusAvailable:   {},
	SpecimenStatusInTransit:   {},
	SpecimenStatusReceived:    {},
	SpecimenStatusConsumed:    {},
}

var allowedTransitions = map[SpecimenStatus]map[SpecimenStatus]struct{}{
	SpecimenStatusAvailable: {
		SpecimenStatusInTransit:   {},
		SpecimenStatusConsumed:    {},
		SpecimenStatusQuarantined: {},
	},
	SpecimenStatusCollected: {
		SpecimenStatusQuarantined: {},
		SpecimenStatusAvailable:   {},
	},
	SpecimenStatusInTransit: {
		SpecimenStatusReceived:    {},
		SpecimenStatusQuarantined: {},
	},
	SpecimenStatusQuarantined: {
		SpecimenStatusAvailable: {},
		SpecimenStatusConsumed:  {},
	},
	SpecimenStatusReceived: {
		SpecimenStatusConsumed:    {},
		SpecimenStatusQuarantined: {},
	},
}

var terminalStatuses = map[SpecimenStatus]struct{}{
	SpecimenStatusConsumed: {},
}

type Specimen struct {
	ID         string
	TrialID    string
	Status     SpecimenStatus
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	OwnerID    string
	Reference  string
	Attributes map[string]string
}

func New(id, trialID, ownerID, reference string, status SpecimenStatus, now time.Time) (Specimen, error) {
	item := Specimen{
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
		return Specimen{}, err
	}
	return item, nil
}

func (item Specimen) Validate() error {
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

func (item Specimen) Clone() Specimen {
	copy := item
	copy.Attributes = make(map[string]string, len(item.Attributes))
	for key, value := range item.Attributes {
		copy.Attributes[key] = value
	}
	return copy
}

func (item Specimen) IsTerminal() bool {
	_, ok := terminalStatuses[item.Status]
	return ok
}

func (item Specimen) CanTransition(next SpecimenStatus) bool {
	allowed, ok := allowedTransitions[item.Status]
	if !ok {
		return false
	}
	_, ok = allowed[next]
	return ok
}

func (item *Specimen) Transition(next SpecimenStatus, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("biological specimen is nil")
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

func (item *Specimen) SetAttribute(key, value string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("biological specimen is nil")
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

func (item *Specimen) RemoveAttribute(key string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("biological specimen is nil")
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

var sharedQueryBuffer []Specimen

func prepareQueryBuffer(capacity int) []Specimen {
	if cap(sharedQueryBuffer) < capacity {
		sharedQueryBuffer = make([]Specimen, 0, capacity)
	}
	sharedQueryBuffer = sharedQueryBuffer[:0]
	return sharedQueryBuffer
}

func NextStatuses(status SpecimenStatus) []SpecimenStatus {
	allowed := allowedTransitions[status]
	result := make([]SpecimenStatus, 0, len(allowed))
	for next := range allowed {
		result = append(result, next)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func ParseStatus(value string) (SpecimenStatus, error) {
	status := SpecimenStatus(strings.ToLower(strings.TrimSpace(value)))
	if _, ok := knownStatuses[status]; !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidStatus, value)
	}
	return status, nil
}
