package site

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrInvalidID         = errors.New("participating research site id is required")
	ErrInvalidTrialID    = errors.New("trial id is required")
	ErrInvalidStatus     = errors.New("invalid participating research site status")
	ErrInvalidVersion    = errors.New("version must be positive")
	ErrInvalidTime       = errors.New("timestamps are invalid")
	ErrInvalidTransition = errors.New("invalid participating research site transition")
	ErrVersionConflict   = errors.New("participating research site version conflict")
)

type SiteStatus string

const (
	SiteStatusPending SiteStatus = "pending"
	SiteStatusActive  SiteStatus = "active"
	SiteStatusPaused  SiteStatus = "paused"
	SiteStatusClosed  SiteStatus = "closed"
)

var knownStatuses = map[SiteStatus]struct{}{
	SiteStatusPending: {},
	SiteStatusActive:  {},
	SiteStatusPaused:  {},
	SiteStatusClosed:  {},
}

var allowedTransitions = map[SiteStatus]map[SiteStatus]struct{}{
	SiteStatusActive: {
		SiteStatusPaused: {},
		SiteStatusClosed: {},
	},
	SiteStatusPaused: {
		SiteStatusActive: {},
		SiteStatusClosed: {},
	},
	SiteStatusPending: {
		SiteStatusActive: {},
	},
}

var terminalStatuses = map[SiteStatus]struct{}{
	SiteStatusClosed: {},
}

type Site struct {
	ID         string
	TrialID    string
	Status     SiteStatus
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	OwnerID    string
	Reference  string
	Attributes map[string]string
}

func New(id, trialID, ownerID, reference string, status SiteStatus, now time.Time) (Site, error) {
	item := Site{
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
		return Site{}, err
	}
	return item, nil
}

func (item Site) Validate() error {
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

func (item Site) Clone() Site {
	copy := item
	copy.Attributes = make(map[string]string, len(item.Attributes))
	for key, value := range item.Attributes {
		copy.Attributes[key] = value
	}
	return copy
}

func (item Site) IsTerminal() bool {
	_, ok := terminalStatuses[item.Status]
	return ok
}

func (item Site) CanTransition(next SiteStatus) bool {
	allowed, ok := allowedTransitions[item.Status]
	if !ok {
		return false
	}
	_, ok = allowed[next]
	return ok
}

func (item *Site) Transition(next SiteStatus, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("participating research site is nil")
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

func (item *Site) SetAttribute(key, value string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("participating research site is nil")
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

func (item *Site) RemoveAttribute(key string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("participating research site is nil")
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

func NextStatuses(status SiteStatus) []SiteStatus {
	allowed := allowedTransitions[status]
	result := make([]SiteStatus, 0, len(allowed))
	for next := range allowed {
		result = append(result, next)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func ParseStatus(value string) (SiteStatus, error) {
	status := SiteStatus(strings.ToLower(strings.TrimSpace(value)))
	if _, ok := knownStatuses[status]; !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidStatus, value)
	}
	return status, nil
}
