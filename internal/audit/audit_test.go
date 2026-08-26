package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/database"
)

// withMemoryDB returns an open in-memory database for audit assertions.
func withMemoryDB(t *testing.T) *database.Database {
	t.Helper()
	db, err := database.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func newEvent(meta map[string]string) Event {
	return Event{ID: "audit-1", ActorID: "actor-1", Action: "trial.created", ObjectType: "trial", ObjectID: "trial-1", Result: "success", RequestID: "req-1", Metadata: meta, OccurredAt: time.Date(2026, 8, 26, 9, 0, 0, 0, time.UTC)}
}

func readMetadata(t *testing.T, db *database.Database, id string) map[string]string {
	t.Helper()
	var raw string
	if err := db.SQL().QueryRow("SELECT metadata_json FROM audit_events WHERE id=?", id).Scan(&raw); err != nil {
		t.Fatalf("read metadata: %v", err)
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatalf("unmarshal metadata: %v", err)
	}
	return out
}

// TestInsertPersistsCommittedMetadataSnapshot verifies the ownership boundary:
// after the caller hands a metadata map to Insert it may keep mutating the
// original map (the reported bug: enriching response fields after creation),
// yet the persisted snapshot must remain frozen at commit time.
func TestInsertPersistsCommittedMetadataSnapshot(t *testing.T) {
	db := withMemoryDB(t)
	ctx := context.Background()
	original := map[string]string{"code": "NOVA-1"}

	if err := db.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		return Insert(ctx, tx, newEvent(original))
	}); err != nil {
		t.Fatalf("insert audit: %v", err)
	}

	// Caller mutates the original map after Insert, mimicking the
	// "reuse original map to enrich response fields" bug.
	original["code"] = "CHANGED"
	original["response_field"] = "late"

	got := readMetadata(t, db, "audit-1")
	if got["code"] != "NOVA-1" {
		t.Fatalf("metadata snapshot drifted after commit: code=%q want NOVA-1", got["code"])
	}
	if _, present := got["response_field"]; present {
		t.Fatalf("post-commit mutation leaked into persisted metadata: %v", got)
	}
}

// TestRetainMetadataIsolatesSnapshot pins the unit-level ownership boundary:
// the returned map is independent of the caller's map.
func TestRetainMetadataIsolatesSnapshot(t *testing.T) {
	in := map[string]string{"a": "1"}
	out := retainMetadata(in)
	if &out == &in {
		t.Fatal("retainMetadata returned the same map reference")
	}
	in["a"] = "2"
	in["b"] = "3"
	if out["a"] != "1" {
		t.Fatalf("snapshot mutated by caller: a=%q want 1", out["a"])
	}
	if _, present := out["b"]; present {
		t.Fatalf("caller addition leaked into snapshot: %v", out)
	}

	if got := retainMetadata(nil); got != nil {
		t.Fatalf("retainMetadata(nil) = %v, want nil", got)
	}
}

// TestPrepareEventSnapshotsMetadata ensures the prepared event owns its
// metadata, independent of the original passed by the caller.
func TestPrepareEventSnapshotsMetadata(t *testing.T) {
	original := map[string]string{"code": "NOVA-1"}
	prepared := prepareEvent(newEvent(original))

	original["code"] = "CHANGED"
	original["late"] = "field"

	if prepared.Metadata["code"] != "NOVA-1" {
		t.Fatalf("prepared event shares metadata with caller: code=%q want NOVA-1", prepared.Metadata["code"])
	}
	if _, present := prepared.Metadata["late"]; present {
		t.Fatalf("post-prepare mutation leaked into prepared event: %v", prepared.Metadata)
	}
}
