package custody

import (
	"testing"
	"time"
)

func TestCustodyCreatedCasesRemainUnchangedAfterDisputeLookup(t *testing.T) {
	now := time.Date(2026, 8, 26, 11, 0, 0, 0, time.UTC)
	firstA, _ := New("first-a", "trial-1", "owner-1", "F-A", CustodyStatusCreated, now)
	firstB, _ := New("first-b", "trial-1", "owner-1", "F-B", CustodyStatusCreated, now.Add(time.Minute))
	secondA, _ := New("second-a", "trial-1", "owner-1", "S-A", CustodyStatusDisputed, now.Add(2*time.Minute))
	secondB, _ := New("second-b", "trial-1", "owner-1", "S-B", CustodyStatusDisputed, now.Add(3*time.Minute))
	items := []Custody{firstA, firstB, secondA, secondB}
	first, err := Query(items, ListOptions{Statuses: []CustodyStatus{CustodyStatusCreated}, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != 2 || len(first.Items) != 2 {
		t.Fatalf("unexpected created page before second query: %+v", first)
	}
	second, err := Query(items, ListOptions{Statuses: []CustodyStatus{CustodyStatusDisputed}, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if second.Total != 2 || second.Items[0].ID != "second-a" {
		t.Fatalf("unexpected disputed page: %+v", second)
	}
	if first.Items[0].ID != "first-a" || first.Items[1].ID != "first-b" {
		t.Fatalf("later query rewrote retained created page: %+v", first.Items)
	}
	if first.Total != 2 {
		t.Fatalf("retained page metadata changed: %+v", first)
	}
}
