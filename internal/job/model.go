package job

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

var (
	ErrInvalidID         = errors.New("durable background job id is required")
	ErrInvalidTrialID    = errors.New("trial id is required")
	ErrInvalidStatus     = errors.New("invalid durable background job status")
	ErrInvalidVersion    = errors.New("version must be positive")
	ErrInvalidTime       = errors.New("timestamps are invalid")
	ErrInvalidTransition = errors.New("invalid durable background job transition")
	ErrVersionConflict   = errors.New("durable background job version conflict")
)

type JobStatus string

const (
	JobStatusQueued    JobStatus = "queued"
	JobStatusRunning   JobStatus = "running"
	JobStatusRetrying  JobStatus = "retrying"
	JobStatusSucceeded JobStatus = "succeeded"
	JobStatusFailed    JobStatus = "failed"
	JobStatusCancelled JobStatus = "cancelled"
)

var knownStatuses = map[JobStatus]struct{}{
	JobStatusQueued:    {},
	JobStatusRunning:   {},
	JobStatusRetrying:  {},
	JobStatusSucceeded: {},
	JobStatusFailed:    {},
	JobStatusCancelled: {},
}

var allowedTransitions = map[JobStatus]map[JobStatus]struct{}{
	JobStatusQueued: {
		JobStatusRunning:   {},
		JobStatusCancelled: {},
	},
	JobStatusRetrying: {
		JobStatusRunning:   {},
		JobStatusFailed:    {},
		JobStatusCancelled: {},
	},
	JobStatusRunning: {
		JobStatusRetrying:  {},
		JobStatusSucceeded: {},
		JobStatusFailed:    {},
		JobStatusCancelled: {},
	},
}

var terminalStatuses = map[JobStatus]struct{}{
	JobStatusSucceeded: {},
	JobStatusFailed:    {},
	JobStatusCancelled: {},
}

type Job struct {
	ID         string
	TrialID    string
	Status     JobStatus
	Version    int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	OwnerID    string
	Reference  string
	Attributes map[string]string
}

func New(id, trialID, ownerID, reference string, status JobStatus, now time.Time) (Job, error) {
	item := Job{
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
		return Job{}, err
	}
	return item, nil
}

func (item Job) Validate() error {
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

func (item Job) Clone() Job {
	copy := item
	copy.Attributes = make(map[string]string, len(item.Attributes))
	for key, value := range item.Attributes {
		copy.Attributes[key] = value
	}
	return copy
}

func (item Job) IsTerminal() bool {
	_, ok := terminalStatuses[item.Status]
	return ok
}

func (item Job) CanTransition(next JobStatus) bool {
	allowed, ok := allowedTransitions[item.Status]
	if !ok {
		return false
	}
	_, ok = allowed[next]
	return ok
}

func (item *Job) Transition(next JobStatus, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("durable background job is nil")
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

func (item *Job) SetAttribute(key, value string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("durable background job is nil")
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

func (item *Job) RemoveAttribute(key string, expectedVersion int64, now time.Time) error {
	if item == nil {
		return errors.New("durable background job is nil")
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

func NextStatuses(status JobStatus) []JobStatus {
	allowed := allowedTransitions[status]
	result := make([]JobStatus, 0, len(allowed))
	for next := range allowed {
		result = append(result, next)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func ParseStatus(value string) (JobStatus, error) {
	status := JobStatus(strings.ToLower(strings.TrimSpace(value)))
	if _, ok := knownStatuses[status]; !ok {
		return "", fmt.Errorf("%w: %q", ErrInvalidStatus, value)
	}
	return status, nil
}
