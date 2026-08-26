package protocol

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrInvalidID         = errors.New("clinical protocol id is required")
	ErrInvalidTrialID    = errors.New("trial id is required")
	ErrInvalidStatus     = errors.New("invalid clinical protocol status")
	ErrInvalidVersion    = errors.New("version must be positive")
	ErrInvalidTime       = errors.New("timestamps are invalid")
	ErrInvalidTransition = errors.New("invalid clinical protocol transition")
	ErrVersionConflict   = errors.New("clinical protocol version conflict")
)

type ProtocolStatus string

const (
	ProtocolStatusDraft     ProtocolStatus = "draft"
	ProtocolStatusActive    ProtocolStatus = "active"
	ProtocolStatusSuspended ProtocolStatus = "suspended"
	ProtocolStatusClosed    ProtocolStatus = "closed"
)

var knownStatuses = map[ProtocolStatus]struct{}{
	ProtocolStatusDraft:     {},
	ProtocolStatusActive:    {},
	ProtocolStatusSuspended: {},
	ProtocolStatusClosed:    {},
}

var allowedTransitions = map[ProtocolStatus]map[ProtocolStatus]struct{}{
	ProtocolStatusActive: {
		ProtocolStatusSuspended: {},
		ProtocolStatusClosed:    {},
	},
	ProtocolStatusDraft: {
		ProtocolStatusActive: {},
	},
	ProtocolStatusSuspended: {
		ProtocolStatusActive: {},
		ProtocolStatusClosed: {},
	},
}

var terminalStatuses = map[ProtocolStatus]struct{}{
	ProtocolStatusClosed: {},
}

type Protocol struct {
	ID         string
	TrialID    string
	Status     ProtocolStatus
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	OwnerID    string
	Reference  string
	Attributes map[string]string
}

func New(id, trialID, ownerID, reference string, status ProtocolStatus, now time.Time) (Protocol, error) {
	item := Protocol{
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
		return Protocol{}, err
	}
	return item, nil
}

func (item Protocol) Validate() error {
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

func (item Protocol) Clone() Protocol {
	copy := item
	copy.Attributes = make(map[string]string, len(item.Attributes))
	for key, value := range item.Attributes {
		copy.Attributes[key] = value
	}
	return copy
}

func (item Protocol) IsTerminal() bool {
	_, ok := terminalStatuses[item.Status]
	return ok
}

func (item Protocol) CanTransition(next ProtocolStatus) bool {
	allowed, ok := allowedTransitions[item.Status]
	if !ok {
		return false
	}
	_, ok = allowed[next]
	return ok
}

func (item *Protocol) Transition(next ProtocolStatus, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("clinical protocol is nil")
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

func (item *Protocol) SetAttribute(key, value string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("clinical protocol is nil")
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

func (item *Protocol) RemoveAttribute(key string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("clinical protocol is nil")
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

var sharedQueryBuffer []Protocol

func prepareQueryBuffer(capacity int) []Protocol {
	if cap(sharedQueryBuffer) < capacity {
		sharedQueryBuffer = make([]Protocol, 0, capacity)
	}
	sharedQueryBuffer = sharedQueryBuffer[:0]
	return sharedQueryBuffer
}

func NextStatuses(status ProtocolStatus) []ProtocolStatus {
	allowed := allowedTransitions[status]
	result := make([]ProtocolStatus, 0, len(allowed))
	for next := range allowed {
		result = append(result, next)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func ParseStatus(value string) (ProtocolStatus, error) {
	status := ProtocolStatus(strings.ToLower(strings.TrimSpace(value)))
	if _, ok := knownStatuses[status]; !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidStatus, value)
	}
	return status, nil
}
