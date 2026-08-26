package participant

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

var ErrTimelineOrder = errors.New("timeline entries are not chronological")

type Event struct {
	Sequence   int64
	EntityID   string
	From       ParticipantStatus
	To         ParticipantStatus
	ActorID    string
	RequestID  string
	Reason     string
	OccurredAt time.Time
}

func (event Event) Validate() error {
	if event.Sequence < 1 {
		return errors.New("event sequence must be positive")
	}
	if event.EntityID == "" || event.ActorID == "" || event.RequestID == "" {
		return errors.New("event identity fields are required")
	}
	if event.OccurredAt.IsZero() {
		return errors.New("event time is required")
	}
	if event.From != "" {
		allowed := allowedTransitions[event.From]
		if _, ok := allowed[event.To]; !ok {
			return fmt.Errorf("%w: %s to %s", ErrInvalidTransition, event.From, event.To)
		}
	}
	return nil
}

type Timeline struct {
	EntityID string
	Events   []Event
}

func (timeline Timeline) Clone() Timeline {
	copy := timeline
	copy.Events = append([]Event(nil), timeline.Events...)
	return copy
}

func (timeline Timeline) Validate() error {
	if timeline.EntityID == "" {
		return ErrInvalidID
	}
	var previous Event
	for index, event := range timeline.Events {
		if err := event.Validate(); err != nil {
			return fmt.Errorf("event %d: %w", index, err)
		}
		if event.EntityID != timeline.EntityID {
			return errors.New("timeline entity mismatch")
		}
		if index > 0 {
			if event.Sequence != previous.Sequence+1 || event.OccurredAt.Before(previous.OccurredAt) || event.From != previous.To {
				return ErrTimelineOrder
			}
		}
		previous = event
	}
	return nil
}

func (timeline *Timeline) Append(from, to ParticipantStatus, actorID, requestID, reason string, occurredAt time.Time) error {
	if timeline == nil {
		return errors.New("timeline is nil")
	}
	sequence := int64(len(timeline.Events) + 1)
	event := Event{Sequence: sequence, EntityID: timeline.EntityID, From: from, To: to, ActorID: actorID, RequestID: requestID, Reason: reason, OccurredAt: occurredAt.UTC()}
	if err := event.Validate(); err != nil {
		return err
	}
	if len(timeline.Events) > 0 {
		previous := timeline.Events[len(timeline.Events)-1]
		if event.From != previous.To || event.OccurredAt.Before(previous.OccurredAt) {
			return ErrTimelineOrder
		}
	}
	timeline.Events = append(timeline.Events, event)
	return nil
}

func (timeline Timeline) Current() (ParticipantStatus, bool) {
	if len(timeline.Events) == 0 {
		return "", false
	}
	return timeline.Events[len(timeline.Events)-1].To, true
}

func (timeline Timeline) At(at time.Time) (ParticipantStatus, bool) {
	if len(timeline.Events) == 0 {
		return "", false
	}
	index := sort.Search(len(timeline.Events), func(index int) bool {
		return timeline.Events[index].OccurredAt.After(at)
	})
	if index == 0 {
		return "", false
	}
	return timeline.Events[index-1].To, true
}

func (timeline Timeline) ByActor(actorID string) []Event {
	result := make([]Event, 0)
	for _, event := range timeline.Events {
		if event.ActorID == actorID {
			result = append(result, event)
		}
	}
	return result
}

func (timeline Timeline) Between(start, end time.Time) []Event {
	result := make([]Event, 0)
	for _, event := range timeline.Events {
		if !event.OccurredAt.Before(start) && event.OccurredAt.Before(end) {
			result = append(result, event)
		}
	}
	return result
}

func (timeline Timeline) Requests() []string {
	seen := map[string]struct{}{}
	result := make([]string, 0)
	for _, event := range timeline.Events {
		if _, ok := seen[event.RequestID]; ok {
			continue
		}
		seen[event.RequestID] = struct{}{}
		result = append(result, event.RequestID)
	}
	sort.Strings(result)
	return result
}
