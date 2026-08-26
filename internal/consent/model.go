package consent

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrInvalidID         = errors.New("versioned informed consent id is required")
	ErrInvalidTrialID    = errors.New("trial id is required")
	ErrInvalidStatus     = errors.New("invalid versioned informed consent status")
	ErrInvalidVersion    = errors.New("version must be positive")
	ErrInvalidTime       = errors.New("timestamps are invalid")
	ErrInvalidTransition = errors.New("invalid versioned informed consent transition")
	ErrVersionConflict   = errors.New("versioned informed consent version conflict")
)

type ConsentStatus string

const (
	ConsentStatusDraft      ConsentStatus = "draft"
	ConsentStatusSigned     ConsentStatus = "signed"
	ConsentStatusRevoked    ConsentStatus = "revoked"
	ConsentStatusSuperseded ConsentStatus = "superseded"
)

var knownStatuses = map[ConsentStatus]struct{}{
	ConsentStatusDraft:      {},
	ConsentStatusSigned:     {},
	ConsentStatusRevoked:    {},
	ConsentStatusSuperseded: {},
}

var allowedTransitions = map[ConsentStatus]map[ConsentStatus]struct{}{
	ConsentStatusDraft: {
		ConsentStatusSigned: {},
	},
	ConsentStatusSigned: {
		ConsentStatusRevoked:    {},
		ConsentStatusSuperseded: {},
	},
}

var terminalStatuses = map[ConsentStatus]struct{}{
	ConsentStatusRevoked:    {},
	ConsentStatusSuperseded: {},
}

type Consent struct {
	ID         string
	TrialID    string
	Status     ConsentStatus
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	OwnerID    string
	Reference  string
	Attributes map[string]string
}

func New(id, trialID, ownerID, reference string, status ConsentStatus, now time.Time) (Consent, error) {
	item := Consent{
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
		return Consent{}, err
	}
	return item, nil
}

func (item Consent) Validate() error {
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

func (item Consent) Clone() Consent {
	copy := item
	copy.Attributes = make(map[string]string, len(item.Attributes))
	for key, value := range item.Attributes {
		copy.Attributes[key] = value
	}
	return copy
}

func (item Consent) IsTerminal() bool {
	_, ok := terminalStatuses[item.Status]
	return ok
}

func (item Consent) CanTransition(next ConsentStatus) bool {
	allowed, ok := allowedTransitions[item.Status]
	if !ok {
		return false
	}
	_, ok = allowed[next]
	return ok
}

func (item *Consent) Transition(next ConsentStatus, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("versioned informed consent is nil")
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

func (item *Consent) SetAttribute(key, value string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("versioned informed consent is nil")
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

func (item *Consent) RemoveAttribute(key string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("versioned informed consent is nil")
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

func NextStatuses(status ConsentStatus) []ConsentStatus {
	allowed := allowedTransitions[status]
	result := make([]ConsentStatus, 0, len(allowed))
	for next := range allowed {
		result = append(result, next)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func ParseStatus(value string) (ConsentStatus, error) {
	status := ConsentStatus(strings.ToLower(strings.TrimSpace(value)))
	if _, ok := knownStatuses[status]; !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidStatus, value)
	}
	return status, nil
}
