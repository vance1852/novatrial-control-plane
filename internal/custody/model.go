package custody

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrInvalidID         = errors.New("specimen chain of custody id is required")
	ErrInvalidTrialID    = errors.New("trial id is required")
	ErrInvalidStatus     = errors.New("invalid specimen chain of custody status")
	ErrInvalidVersion    = errors.New("version must be positive")
	ErrInvalidTime       = errors.New("timestamps are invalid")
	ErrInvalidTransition = errors.New("invalid specimen chain of custody transition")
	ErrVersionConflict   = errors.New("specimen chain of custody version conflict")
)

type CustodyStatus string

const (
	CustodyStatusCreated  CustodyStatus = "created"
	CustodyStatusAccepted CustodyStatus = "accepted"
	CustodyStatusDisputed CustodyStatus = "disputed"
	CustodyStatusVoided   CustodyStatus = "voided"
)

var knownStatuses = map[CustodyStatus]struct{}{
	CustodyStatusCreated:  {},
	CustodyStatusAccepted: {},
	CustodyStatusDisputed: {},
	CustodyStatusVoided:   {},
}

var allowedTransitions = map[CustodyStatus]map[CustodyStatus]struct{}{
	CustodyStatusCreated: {
		CustodyStatusAccepted: {},
		CustodyStatusDisputed: {},
		CustodyStatusVoided:   {},
	},
	CustodyStatusDisputed: {
		CustodyStatusAccepted: {},
		CustodyStatusVoided:   {},
	},
}

var terminalStatuses = map[CustodyStatus]struct{}{
	CustodyStatusAccepted: {},
	CustodyStatusVoided:   {},
}

type Custody struct {
	ID         string
	TrialID    string
	Status     CustodyStatus
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	OwnerID    string
	Reference  string
	Attributes map[string]string
}

func New(id, trialID, ownerID, reference string, status CustodyStatus, now time.Time) (Custody, error) {
	item := Custody{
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
		return Custody{}, err
	}
	return item, nil
}

func (item Custody) Validate() error {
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

func (item Custody) Clone() Custody {
	copy := item
	copy.Attributes = make(map[string]string, len(item.Attributes))
	for key, value := range item.Attributes {
		copy.Attributes[key] = value
	}
	return copy
}

func (item Custody) IsTerminal() bool {
	_, ok := terminalStatuses[item.Status]
	return ok
}

func (item Custody) CanTransition(next CustodyStatus) bool {
	allowed, ok := allowedTransitions[item.Status]
	if !ok {
		return false
	}
	_, ok = allowed[next]
	return ok
}

func (item *Custody) Transition(next CustodyStatus, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("specimen chain of custody is nil")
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

func (item *Custody) SetAttribute(key, value string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("specimen chain of custody is nil")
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

func (item *Custody) RemoveAttribute(key string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("specimen chain of custody is nil")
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

var sharedQueryBuffer []Custody

func prepareQueryBuffer(capacity int) []Custody {
	if cap(sharedQueryBuffer) < capacity {
		sharedQueryBuffer = make([]Custody, 0, capacity)
	}
	sharedQueryBuffer = sharedQueryBuffer[:0]
	return sharedQueryBuffer
}

func NextStatuses(status CustodyStatus) []CustodyStatus {
	allowed := allowedTransitions[status]
	result := make([]CustodyStatus, 0, len(allowed))
	for next := range allowed {
		result = append(result, next)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func ParseStatus(value string) (CustodyStatus, error) {
	status := CustodyStatus(strings.ToLower(strings.TrimSpace(value)))
	if _, ok := knownStatuses[status]; !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidStatus, value)
	}
	return status, nil
}
