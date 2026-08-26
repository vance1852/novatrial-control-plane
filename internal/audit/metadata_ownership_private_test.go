package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"testing"
	"time"
)

func TestAuditEventOwnsMetadataDuringInsert(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	metadata := map[string]string{"site_id": "site-original"}
	event := Event{ID: "audit-own", ActorID: "manager-1", Action: "participant.enrolled", ObjectType: "participant", ObjectID: "participant-1", Result: "success", RequestID: "request-1", Metadata: metadata, OccurredAt: time.Date(2026, 8, 26, 14, 0, 0, 0, time.UTC)}
	err = db.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
		prepared := prepareEvent(event)
		metadata["site_id"] = "site-mutated"
		return Insert(ctx, tx, prepared)
	})
	if err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := db.SQL().QueryRow("SELECT metadata_json FROM audit_events WHERE id='audit-own'").Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var stored map[string]string
	if err := json.Unmarshal([]byte(raw), &stored); err != nil {
		t.Fatal(err)
	}
	if stored["site_id"] != "site-original" {
		t.Fatalf("audit metadata followed caller mutation: %s", raw)
	}
}
