package protocol

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

func fixedTime() time.Time {
	return time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)
}

func TestNewProtocolValidatesIdentityAndStatus(t *testing.T) {
	now := fixedTime()
	item, err := New("id-1", "trial-1", "owner-1", "ref-1", ProtocolStatusDraft, now)
	if err != nil {
		t.Fatalf("new item: %v", err)
	}
	if item.ID != "id-1" || item.TrialID != "trial-1" || item.Status != ProtocolStatusDraft {
		t.Fatalf("unexpected item: %+v", item)
	}
	if item.Version != 1 || !item.CreatedAt.Equal(now) || !item.UpdatedAt.Equal(now) {
		t.Fatalf("unexpected lifecycle metadata: %+v", item)
	}
	_, err = New("", "trial-1", "owner-1", "ref-1", ProtocolStatusDraft, now)
	if !errors.Is(err, ErrInvalidID) {
		t.Fatalf("expected invalid id, got %v", err)
	}
	_, err = New("id-1", "", "owner-1", "ref-1", ProtocolStatusDraft, now)
	if !errors.Is(err, ErrInvalidTrialID) {
		t.Fatalf("expected invalid trial id, got %v", err)
	}
	_, err = New("id-1", "trial-1", "owner-1", "ref-1", ProtocolStatus("unknown"), now)
	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected invalid status, got %v", err)
	}
}

func TestProtocolTransitionChecksVersionAndState(t *testing.T) {
	now := fixedTime()
	item, err := New("id-1", "trial-1", "owner-1", "ref-1", ProtocolStatusDraft, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := item.Transition(ProtocolStatusActive, 99, now.Add(time.Minute)); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("expected version conflict, got %v", err)
	}
	if err := item.Transition(ProtocolStatusActive, 1, now.Add(time.Minute)); err != nil {
		t.Fatalf("valid transition: %v", err)
	}
	if item.Status != ProtocolStatusActive || item.Version != 2 {
		t.Fatalf("transition not applied: %+v", item)
	}
	if err := item.Transition(ProtocolStatus("missing"), 2, now.Add(2*time.Minute)); !errors.Is(err, ErrInvalidTransition) {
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

func TestProtocolTimelineRequiresContinuity(t *testing.T) {
	now := fixedTime()
	timeline := Timeline{EntityID: "id-1"}
	if err := timeline.Append(ProtocolStatusDraft, ProtocolStatusActive, "actor-1", "request-1", "activate", now); err != nil {
		t.Fatalf("append event: %v", err)
	}
	if err := timeline.Validate(); err != nil {
		t.Fatalf("validate timeline: %v", err)
	}
	current, ok := timeline.Current()
	if !ok || current != ProtocolStatusActive {
		t.Fatalf("unexpected current state: %s %v", current, ok)
	}
	state, ok := timeline.At(now)
	if !ok || state != ProtocolStatusActive {
		t.Fatalf("unexpected historical state: %s %v", state, ok)
	}
	if err := timeline.Append(ProtocolStatusDraft, ProtocolStatusActive, "actor-1", "request-2", "invalid", now.Add(time.Minute)); err == nil {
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

func TestProtocolQueryFiltersSortsAndPaginates(t *testing.T) {
	now := fixedTime()
	items := make([]Protocol, 0, 4)
	for index := 0; index < 4; index++ {
		item, err := New(string(rune('a'+index)), "trial-1", "owner-1", "REF", ProtocolStatusDraft, now.Add(time.Duration(index)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	other, err := New("outside", "trial-2", "owner-2", "OTHER", ProtocolStatusDraft, now)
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

func TestProtocolQueryDoesNotMutateReturnedPage(t *testing.T) {
	now := fixedTime()
	drafts := make([]Protocol, 0, 3)
	for index := 0; index < 3; index++ {
		item, err := New(string(rune('a'+index)), "trial-1", "owner-1", "REF", ProtocolStatusDraft, now.Add(time.Duration(index)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		drafts = append(drafts, item)
	}
	actives := make([]Protocol, 0, 2)
	for index := 0; index < 2; index++ {
		item, err := New(string(rune('x'+index)), "trial-1", "owner-1", "REF", ProtocolStatusActive, now.Add(time.Duration(index)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		actives = append(actives, item)
	}

	snapshot, err := Query(drafts, ListOptions{TrialID: "trial-1", Limit: 50})
	if err != nil {
		t.Fatalf("query drafts: %v", err)
	}
	if snapshot.Total != 3 || len(snapshot.Items) != 3 {
		t.Fatalf("unexpected draft snapshot: %+v", snapshot)
	}
	for _, item := range snapshot.Items {
		if item.Status != ProtocolStatusDraft {
			t.Fatalf("draft snapshot contains %s item", item.Status)
		}
	}

	// A second query against a different directory must not rewrite the
	// already-returned review snapshot, even though both queries share the
	// package-level scratch buffer.
	if _, err := Query(actives, ListOptions{TrialID: "trial-1", Limit: 50}); err != nil {
		t.Fatalf("query actives: %v", err)
	}

	if snapshot.Total != 3 || len(snapshot.Items) != 3 {
		t.Fatalf("snapshot mutated by later query: %+v", snapshot)
	}
	for _, item := range snapshot.Items {
		if item.Status != ProtocolStatusDraft {
			t.Fatalf("review snapshot overwritten: item %q is now %s", item.ID, item.Status)
		}
	}
}

func TestProtocolParseAndNextStatuses(t *testing.T) {
	status, err := ParseStatus("draft")
	if err != nil || status != ProtocolStatusDraft {
		t.Fatalf("parse status: %s %v", status, err)
	}
	if _, err := ParseStatus("not-real"); !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected invalid status, got %v", err)
	}
	next := NextStatuses(ProtocolStatusDraft)
	if len(next) == 0 {
		t.Fatal("expected at least one next status")
	}
	terminal := ProtocolStatus("closed")
	if got := NextStatuses(terminal); len(got) != 0 {
		t.Fatalf("terminal status has transitions: %v", got)
	}
}
