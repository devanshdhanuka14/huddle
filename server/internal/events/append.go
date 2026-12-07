// server/internal/events/append.go
package events

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/devanshdhanuka14/huddle/server/internal/store/db"
)

// Event types: the only values allowed in events.type (the migration's CHECK has the same list).
const (
	RunCreated          = "run_created"
	InstructionReceived = "instruction_received"
	RunPaused           = "run_paused"
	RunResumed          = "run_resumed"
	RunCancelled        = "run_cancelled"
	StepAttemptStarted  = "step_attempt_started"
	StepAttemptFailed   = "step_attempt_failed"
	StepCompleted       = "step_completed"
	RunCompleted        = "run_completed"
	RunFailed           = "run_failed"
)

// Actor is who caused an event.
type Actor struct {
	Kind string `json:"kind"`           // "user", "worker" or "system"
	ID   string `json:"id,omitempty"`   // e.g. "worker-2"
	Name string `json:"name,omitempty"` // e.g. "Riya" (self-declared)
}

// Append adds one event to a run with the next gap-free seq.
// q MUST come from store.InTx: the seq bump and the insert are only safe
// inside the same transaction as the state change the event describes.
func Append(ctx context.Context, q *db.Queries, runID uuid.UUID,
	eventType string, actor Actor, payload any) (db.Event, error) {

	actorJSON, err := json.Marshal(actor)
	if err != nil {
		return db.Event{}, fmt.Errorf("encode actor: %w", err)
	}
	payloadJSON, err := json.Marshal(payload)
	if err != nil {
		return db.Event{}, fmt.Errorf("encode payload: %w", err)
	}

	// 1. Lock the run row and take the next number.
	seq, err := q.BumpRunSeq(ctx, runID)
	if err != nil {
		return db.Event{}, fmt.Errorf("bump seq for run %s: %w", runID, err)
	}

	// 2. Store the event with that number.
	ev, err := q.InsertEvent(ctx, db.InsertEventParams{
		RunID:   runID,
		Seq:     seq,
		Type:    eventType,
		Actor:   actorJSON,
		Payload: payloadJSON,
	})
	if err != nil {
		return db.Event{}, fmt.Errorf("insert event seq %d: %w", seq, err)
	}
	return ev, nil
}