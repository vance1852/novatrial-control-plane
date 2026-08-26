package quality

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrInvalidID         = errors.New("laboratory quality review id is required")
	ErrInvalidTrialID    = errors.New("trial id is required")
	ErrInvalidStatus     = errors.New("invalid laboratory quality review status")
	ErrInvalidVersion    = errors.New("version must be positive")
	ErrInvalidTime       = errors.New("timestamps are invalid")
	ErrInvalidTransition = errors.New("invalid laboratory quality review transition")
	ErrVersionConflict   = errors.New("laboratory quality review version conflict")
)

type ReviewStatus string

const (
	ReviewStatusPending    ReviewStatus = "pending"
	ReviewStatusAccepted   ReviewStatus = "accepted"
	ReviewStatusRejected   ReviewStatus = "rejected"
	ReviewStatusSuperseded ReviewStatus = "superseded"
)

var knownStatuses = map[ReviewStatus]struct{}{
	ReviewStatusPending:    {},
	ReviewStatusAccepted:   {},
	ReviewStatusRejected:   {},
	ReviewStatusSuperseded: {},
}

var allowedTransitions = map[ReviewStatus]map[ReviewStatus]struct{}{
	ReviewStatusAccepted: {
		ReviewStatusSuperseded: {},
	},
	ReviewStatusPending: {
		ReviewStatusAccepted: {},
		ReviewStatusRejected: {},
	},
	ReviewStatusRejected: {
		ReviewStatusSuperseded: {},
	},
}

var terminalStatuses = map[ReviewStatus]struct{}{
	ReviewStatusAccepted:   {},
	ReviewStatusRejected:   {},
	ReviewStatusSuperseded: {},
}

type Review struct {
	ID         string
	TrialID    string
	Status     ReviewStatus
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	OwnerID    string
	Reference  string
	Attributes map[string]string
}

func New(id, trialID, ownerID, reference string, status ReviewStatus, now time.Time) (Review, error) {
	item := Review{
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
		return Review{}, err
	}
	return item, nil
}

func (item Review) Validate() error {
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

func (item Review) Clone() Review {
	copy := item
	copy.Attributes = make(map[string]string, len(item.Attributes))
	for key, value := range item.Attributes {
		copy.Attributes[key] = value
	}
	return copy
}

func (item Review) IsTerminal() bool {
	_, ok := terminalStatuses[item.Status]
	return ok
}

func (item Review) CanTransition(next ReviewStatus) bool {
	allowed, ok := allowedTransitions[item.Status]
	if !ok {
		return false
	}
	_, ok = allowed[next]
	return ok
}

func (item *Review) Transition(next ReviewStatus, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("laboratory quality review is nil")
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

func (item *Review) SetAttribute(key, value string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("laboratory quality review is nil")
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

func (item *Review) RemoveAttribute(key string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("laboratory quality review is nil")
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

var sharedQueryBuffer []Review

func prepareQueryBuffer(capacity int) []Review {
	if cap(sharedQueryBuffer) < capacity {
		sharedQueryBuffer = make([]Review, 0, capacity)
	}
	sharedQueryBuffer = sharedQueryBuffer[:0]
	return sharedQueryBuffer
}

func NextStatuses(status ReviewStatus) []ReviewStatus {
	allowed := allowedTransitions[status]
	result := make([]ReviewStatus, 0, len(allowed))
	for next := range allowed {
		result = append(result, next)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func ParseStatus(value string) (ReviewStatus, error) {
	status := ReviewStatus(strings.ToLower(strings.TrimSpace(value)))
	if _, ok := knownStatuses[status]; !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidStatus, value)
	}
	return status, nil
}
