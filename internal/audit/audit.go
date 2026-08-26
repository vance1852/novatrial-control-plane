package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type Event struct {
	ID, ActorID, Action, ObjectType, ObjectID, Result, RequestID string
	Metadata                                                     map[string]string
	OccurredAt                                                   time.Time
}

func (event Event) Validate() error {
	values := map[string]string{"id": event.ID, "actor_id": event.ActorID, "action": event.Action, "object_type": event.ObjectType, "object_id": event.ObjectID, "result": event.Result, "request_id": event.RequestID}
	for name, value := range values {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("%s is required", name)
		}
	}
	if event.OccurredAt.IsZero() {
		return errors.New("occurred_at is required")
	}
	return nil
}

// retainMetadata returns an independent copy of input so the audit package
// owns a stable snapshot of the metadata at the point of insertion. Callers
// may keep mutating the original map (for example, enriching response fields
// after handing the event to the writer) without changing what is persisted
// and without racing with the write goroutine. Map values are strings, which
// are immutable, so a shallow copy fully isolates the snapshot.
func retainMetadata(input map[string]string) map[string]string {
	if input == nil {
		return nil
	}
	copied := make(map[string]string, len(input))
	for key, value := range input {
		copied[key] = value
	}
	return copied
}

func prepareEvent(event Event) Event {
	event.Metadata = retainMetadata(event.Metadata)
	return event
}

func Insert(ctx context.Context, tx *sql.Tx, event Event) error {
	event = prepareEvent(event)
	if err := event.Validate(); err != nil {
		return err
	}
	metadata, err := json.Marshal(event.Metadata)
	if err != nil {
		return fmt.Errorf("marshal audit metadata: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_events(id, actor_id, action, object_type, object_id, result, request_id, metadata_json, occurred_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`, event.ID, event.ActorID, event.Action, event.ObjectType, event.ObjectID, event.Result, event.RequestID, string(metadata), event.OccurredAt.UTC().Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("insert audit event: %w", err)
	}
	return nil
}
