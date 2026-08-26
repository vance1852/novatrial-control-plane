package participant

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func fixedTime() time.Time {
	return time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
}

func TestNewParticipantValidatesIdentityAndStatus(t *testing.T) {
	now := fixedTime()
	item, err := New("id-1", "trial-1", "owner-1", "ref-1", ParticipantStatusScreening, now)
	if err != nil {
		t.Fatalf("new item: %v", err)
	}
	if item.ID != "id-1" || item.TrialID != "trial-1" || item.Status != ParticipantStatusScreening {
		t.Fatalf("unexpected item: %+v", item)
	}
	if item.Version != 1 || !item.CreatedAt.Equal(now) || !item.UpdatedAt.Equal(now) {
		t.Fatalf("unexpected lifecycle metadata: %+v", item)
	}
	_, err = New("", "trial-1", "owner-1", "ref-1", ParticipantStatusScreening, now)
	if !errors.Is(err, ErrInvalidID) {
		t.Fatalf("expected invalid id, got %v", err)
	}
	_, err = New("id-1", "", "owner-1", "ref-1", ParticipantStatusScreening, now)
	if !errors.Is(err, ErrInvalidTrialID) {
		t.Fatalf("expected invalid trial id, got %v", err)
	}
	_, err = New("id-1", "trial-1", "owner-1", "ref-1", ParticipantStatus("unknown"), now)
	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected invalid status, got %v", err)
	}
}

func TestParticipantTransitionChecksVersionAndState(t *testing.T) {
	now := fixedTime()
	item, err := New("id-1", "trial-1", "owner-1", "ref-1", ParticipantStatusScreening, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := item.Transition(ParticipantStatusEnrolled, 99, now.Add(time.Minute)); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected version conflict, got %v", err)
	}
	if err := item.Transition(ParticipantStatusEnrolled, 1, now.Add(time.Minute)); err != nil {
		t.Fatalf("valid transition: %v", err)
	}
	if item.Status != ParticipantStatusEnrolled || item.Version != 2 {
		t.Fatalf("transition not applied: %+v", item)
	}
	if err := item.Transition(ParticipantStatus("missing"), 2, now.Add(2*time.Minute)); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("expected invalid transition, got %v", err)
	}
	if err := item.SetAttribute("lab", "central", 2, now.Add(2*time.Minute)); err != nil {
		t.Fatalf("set attribute: %v", err)
	}
	clone := item.Clone()
	clone.Attributes["lab"] = "changed"
	if item.Attributes["lab"] != "central" {
		t.Fatal("clone shared attributes")
	}
	if err := item.RemoveAttribute("lab", 3, now.Add(3*time.Minute)); err != nil {
		t.Fatalf("remove attribute: %v", err)
	}
}

func TestParticipantTimelineRequiresContinuity(t *testing.T) {
	now := fixedTime()
	timeline := Timeline{EntityID: "id-1"}
	if err := timeline.Append(ParticipantStatusScreening, ParticipantStatusEnrolled, "actor-1", "request-1", "activate", now); err != nil {
		t.Fatalf("append event: %v", err)
	}
	if err := timeline.Validate(); err != nil {
		t.Fatalf("validate timeline: %v", err)
	}
	current, ok := timeline.Current()
	if !ok || current != ParticipantStatusEnrolled {
		t.Fatalf("unexpected current state: %s %v", current, ok)
	}
	state, ok := timeline.At(now)
	if !ok || state != ParticipantStatusEnrolled {
		t.Fatalf("unexpected historical state: %s %v", state, ok)
	}
	if err := timeline.Append(ParticipantStatusScreening, ParticipantStatusEnrolled, "actor-1", "request-2", "invalid", now.Add(time.Minute)); err == nil {
		t.Fatal("expected continuity error")
	}
	requests := timeline.Requests()
	if !reflect.DeepEqual(requests, []string{"request-1"}) {
		t.Fatalf("unexpected requests: %v", requests)
	}
	copy := timeline.Clone()
	copy.Events[0].Reason = "changed"
	if timeline.Events[0].Reason != "activate" {
		t.Fatal("timeline clone shared event storage")
	}
}

func TestParticipantQueryFiltersSortsAndPaginates(t *testing.T) {
	now := fixedTime()
	items := make([]Participant, 0, 4)
	for index := 0; index < 4; index++ {
		item, err := New(string(rune('a'+index)), "trial-1", "owner-1", "REF", ParticipantStatusScreening, now.Add(time.Duration(index)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	other, err := New("outside", "trial-2", "owner-2", "OTHER", ParticipantStatusScreening, now)
	if err != nil {
		t.Fatal(err)
	}
	items = append(items, other)
	page, err := Query(items, ListOptions{TrialID: "trial-1", ReferencePrefix: "re", Limit: 2, Offset: 1, Descending: true})
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	if page.Total != 4 || len(page.Items) != 2 || page.Items[0].ID != "c" || page.Items[1].ID != "b" {
		t.Fatalf("unexpected page: %+v", page)
	}
	empty, err := Query(items, ListOptions{TrialID: "missing", Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if empty.Total != 0 || len(empty.Items) != 0 {
		t.Fatalf("expected empty page: %+v", empty)
	}
	if _, err := Query(items, ListOptions{Limit: 201}); err == nil {
		t.Fatal("expected invalid limit")
	}
	summary := Summarize(items)
	if len(summary) == 0 || summary[0].Count == 0 {
		t.Fatalf("unexpected summary: %+v", summary)
	}
}

func TestParticipantParseAndNextStatuses(t *testing.T) {
	status, err := ParseStatus("screening")
	if err != nil || status != ParticipantStatusScreening {
		t.Fatalf("parse status: %s %v", status, err)
	}
	if _, err := ParseStatus("not-real"); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected invalid status, got %v", err)
	}
	next := NextStatuses(ParticipantStatusScreening)
	if len(next) == 0 {
		t.Fatal("expected at least one next status")
	}
	terminal := ParticipantStatus("completed")
	if got := NextStatuses(terminal); len(got) != 0 {
		t.Fatalf("terminal status has transitions: %v", got)
	}
}
