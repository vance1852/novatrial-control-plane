package participant

import (
	"testing"
	"time"
)

func TestParticipantSearchPageRemainsStableAcrossQueries(t *testing.T) {
	now := time.Date(2026, 8, 26, 11, 0, 0, 0, time.UTC)
	screeningA, _ := New("screen-a", "trial-1", "site-1", "S-A", ParticipantStatusScreening, now)
	screeningB, _ := New("screen-b", "trial-1", "site-1", "S-B", ParticipantStatusScreening, now.Add(time.Minute))
	enrolledA, _ := New("enrolled-a", "trial-1", "site-1", "E-A", ParticipantStatusEnrolled, now.Add(2*time.Minute))
	enrolledB, _ := New("enrolled-b", "trial-1", "site-1", "E-B", ParticipantStatusEnrolled, now.Add(3*time.Minute))
	items := []Participant{screeningA, screeningB, enrolledA, enrolledB}
	first, err := Query(items, ListOptions{Statuses: []ParticipantStatus{ParticipantStatusScreening}, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != 2 || len(first.Items) != 2 {
		t.Fatalf("unexpected screening page before second query: %+v", first)
	}
	second, err := Query(items, ListOptions{Statuses: []ParticipantStatus{ParticipantStatusEnrolled}, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if second.Total != 2 || second.Items[0].ID != "enrolled-a" {
		t.Fatalf("unexpected enrolled page: %+v", second)
	}
	if first.Items[0].ID != "screen-a" || first.Items[1].ID != "screen-b" {
		t.Fatalf("later query rewrote retained screening page: %+v", first.Items)
	}
	if first.Total != 2 {
		t.Fatalf("retained page metadata changed: %+v", first)
	}
}
