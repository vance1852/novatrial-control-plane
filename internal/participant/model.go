package participant

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrInvalidID         = errors.New("trial participant id is required")
	ErrInvalidTrialID    = errors.New("trial id is required")
	ErrInvalidStatus     = errors.New("invalid trial participant status")
	ErrInvalidVersion    = errors.New("version must be positive")
	ErrInvalidTime       = errors.New("timestamps are invalid")
	ErrInvalidTransition = errors.New("invalid trial participant transition")
	ErrVersionConflict   = errors.New("trial participant version conflict")
)

type ParticipantStatus string

const (
	ParticipantStatusScreening ParticipantStatus = "screening"
	ParticipantStatusEnrolled  ParticipantStatus = "enrolled"
	ParticipantStatusWithdrawn ParticipantStatus = "withdrawn"
	ParticipantStatusCompleted ParticipantStatus = "completed"
)

var knownStatuses = map[ParticipantStatus]struct{}{
	ParticipantStatusScreening: {},
	ParticipantStatusEnrolled:  {},
	ParticipantStatusWithdrawn: {},
	ParticipantStatusCompleted: {},
}

var allowedTransitions = map[ParticipantStatus]map[ParticipantStatus]struct{}{
	ParticipantStatusEnrolled: {
		ParticipantStatusWithdrawn: {},
		ParticipantStatusCompleted: {},
	},
	ParticipantStatusScreening: {
		ParticipantStatusEnrolled:  {},
		ParticipantStatusWithdrawn: {},
	},
}

var terminalStatuses = map[ParticipantStatus]struct{}{
	ParticipantStatusWithdrawn: {},
	ParticipantStatusCompleted: {},
}

type Participant struct {
	ID         string
	TrialID    string
	Status     ParticipantStatus
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	OwnerID    string
	Reference  string
	Attributes map[string]string
}

func New(id, trialID, ownerID, reference string, status ParticipantStatus, now time.Time) (Participant, error) {
	item := Participant{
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
		return Participant{}, err
	}
	return item, nil
}

func (item Participant) Validate() error {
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

func (item Participant) Clone() Participant {
	copy := item
	copy.Attributes = make(map[string]string, len(item.Attributes))
	for key, value := range item.Attributes {
		copy.Attributes[key] = value
	}
	return copy
}

func (item Participant) IsTerminal() bool {
	_, ok := terminalStatuses[item.Status]
	return ok
}

func (item Participant) CanTransition(next ParticipantStatus) bool {
	allowed, ok := allowedTransitions[item.Status]
	if !ok {
		return false
	}
	_, ok = allowed[next]
	return ok
}

func (item *Participant) Transition(next ParticipantStatus, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("trial participant is nil")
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

func (item *Participant) SetAttribute(key, value string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("trial participant is nil")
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

func (item *Participant) RemoveAttribute(key string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("trial participant is nil")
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

var sharedQueryBuffer []Participant

func prepareQueryBuffer(capacity int) []Participant {
	if cap(sharedQueryBuffer) < capacity {
		sharedQueryBuffer = make([]Participant, 0, capacity)
	}
	sharedQueryBuffer = sharedQueryBuffer[:0]
	return sharedQueryBuffer
}

func NextStatuses(status ParticipantStatus) []ParticipantStatus {
	allowed := allowedTransitions[status]
	result := make([]ParticipantStatus, 0, len(allowed))
	for next := range allowed {
		result = append(result, next)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func ParseStatus(value string) (ParticipantStatus, error) {
	status := ParticipantStatus(strings.ToLower(strings.TrimSpace(value)))
	if _, ok := knownStatuses[status]; !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidStatus, value)
	}
	return status, nil
}
