package idempotency

import (
	"context"
	"database/sql"
	"github.com/vance1852/novatrial-control-plane/internal/database"
	"testing"
	"time"
)

func TestCompletedReplayBodyIsAnImmutableSnapshot(t *testing.T) {
	ctx := context.Background()
	db, err := database.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	now := time.Date(2026, 8, 26, 15, 0, 0, 0, time.UTC)
	scope := Scope("manager", "POST", "/enrollments")
	hash := RequestHash([]byte(`{}`))
	_, err = db.SQL().Exec("INSERT INTO idempotency_keys(scope,key,request_hash,owner_token,status,response_code,response_body,expires_at,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)", scope, "key-1", hash, "owner", "completed", 201, []byte(`{"participant":"p1"}`), now.Add(time.Hour).Format(time.RFC3339Nano), now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		t.Fatal(err)
	}
	read := func() Replay {
		var replay Replay
		err := db.WithinTx(ctx, nil, func(ctx context.Context, tx *sql.Tx) error {
			var err error
			replay, err = Begin(ctx, tx, scope, "key-1", hash, "reader", now, time.Minute)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return replay
	}
	first := read()
	first.Body[0] = 'X'
	second := read()
	if string(second.Body) != `{"participant":"p1"}` {
		t.Fatalf("later replay reused caller-mutated body: %q", second.Body)
	}
	var stored []byte
	if err := db.SQL().QueryRow("SELECT response_body FROM idempotency_keys WHERE scope=? AND key=?", scope, "key-1").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if string(stored) != `{"participant":"p1"}` {
		t.Fatalf("database body changed: %q", stored)
	}
}
