package quality

import (
	"testing"
	"time"
)

func TestQualityReviewQueueSnapshotSurvivesFollowUpSearch(t *testing.T) {
	now := time.Date(2026, 8, 26, 11, 0, 0, 0, time.UTC)
	firstA, _ := New("first-a", "trial-1", "owner-1", "F-A", ReviewStatusPending, now)
	firstB, _ := New("first-b", "trial-1", "owner-1", "F-B", ReviewStatusPending, now.Add(time.Minute))
	secondA, _ := New("second-a", "trial-1", "owner-1", "S-A", ReviewStatusAccepted, now.Add(2*time.Minute))
	secondB, _ := New("second-b", "trial-1", "owner-1", "S-B", ReviewStatusAccepted, now.Add(3*time.Minute))
	items := []Review{firstA, firstB, secondA, secondB}
	first, err := Query(items, ListOptions{Statuses: []ReviewStatus{ReviewStatusPending}, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != 2 || len(first.Items) != 2 {
		t.Fatalf("unexpected pending page before second query: %+v", first)
	}
	second, err := Query(items, ListOptions{Statuses: []ReviewStatus{ReviewStatusAccepted}, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if second.Total != 2 || second.Items[0].ID != "second-a" {
		t.Fatalf("unexpected accepted page: %+v", second)
	}
	if first.Items[0].ID != "first-a" || first.Items[1].ID != "first-b" {
		t.Fatalf("later query rewrote retained pending page: %+v", first.Items)
	}
	if first.Total != 2 {
		t.Fatalf("retained page metadata changed: %+v", first)
	}
}
