package protocol

import (
	"testing"
	"time"
)

func TestDraftProtocolReviewSurvivesActiveCatalogQuery(t *testing.T) {
	now := time.Date(2026, 8, 26, 11, 0, 0, 0, time.UTC)
	firstA, _ := New("first-a", "trial-1", "owner-1", "F-A", ProtocolStatusDraft, now)
	firstB, _ := New("first-b", "trial-1", "owner-1", "F-B", ProtocolStatusDraft, now.Add(time.Minute))
	secondA, _ := New("second-a", "trial-1", "owner-1", "S-A", ProtocolStatusActive, now.Add(2*time.Minute))
	secondB, _ := New("second-b", "trial-1", "owner-1", "S-B", ProtocolStatusActive, now.Add(3*time.Minute))
	items := []Protocol{firstA, firstB, secondA, secondB}
	first, err := Query(items, ListOptions{Statuses: []ProtocolStatus{ProtocolStatusDraft}, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != 2 || len(first.Items) != 2 {
		t.Fatalf("unexpected draft page before second query: %+v", first)
	}
	second, err := Query(items, ListOptions{Statuses: []ProtocolStatus{ProtocolStatusActive}, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if second.Total != 2 || second.Items[0].ID != "second-a" {
		t.Fatalf("unexpected active page: %+v", second)
	}
	if first.Items[0].ID != "first-a" || first.Items[1].ID != "first-b" {
		t.Fatalf("later query rewrote retained draft page: %+v", first.Items)
	}
	if first.Total != 2 {
		t.Fatalf("retained page metadata changed: %+v", first)
	}
}
