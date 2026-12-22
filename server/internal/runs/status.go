// server/internal/runs/status.go
package runs

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devanshdhanuka14/huddle/server/internal/events"
	"github.com/devanshdhanuka14/huddle/server/internal/store"
	"github.com/devanshdhanuka14/huddle/server/internal/store/db"
)

const (
	ActionPause  = "pause"
	ActionResume = "resume"
	ActionCancel = "cancel"
)

// transition describes one action: which states it may start from,
// which state it leads to, and which event records it.
type transition struct {
	from  []string
	to    string
	event string
}

// The run state machine (plan Section 2), as data.
var transitions = map[string]transition{
	ActionPause:  {from: []string{"running"}, to: "paused", event: events.RunPaused},
	ActionResume: {from: []string{"paused"}, to: "running", event: events.RunResumed},
	ActionCancel: {from: []string{"running", "paused"}, to: "cancelled", event: events.RunCancelled},
}

type ChangeInput struct {
	RunID    uuid.UUID
	ActionID uuid.UUID
	Action   string // ActionPause, ActionResume or ActionCancel
	ByRole   string
}

// ChangeResult is the run's status afterwards. Seq is nil when nothing changed.
type ChangeResult struct {
	Status string
	Seq    *int64
}

// ChangeStatus pauses, resumes or cancels a run in one transaction.
func ChangeStatus(ctx context.Context, pool *pgxpool.Pool, in ChangeInput) (ChangeResult, error) {
	// 1. Which action?
	t, ok := transitions[in.Action]
	if !ok {
		return ChangeResult{}, fmt.Errorf("unknown action %q", in.Action)
	}

	var result ChangeResult
	err := store.InTx(ctx, pool, func(q *db.Queries) error {
		// 2. Lock the run: concurrent clicks on this run take turns.
		run, err := q.LockRun(ctx, in.RunID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRunNotFound
		}
		if err != nil {
			return fmt.Errorf("lock run: %w", err)
		}

		// 3. Retry of an action we already stored? Same answer as before.
		seq, err := q.GetEventSeqByActionID(ctx, db.GetEventSeqByActionIDParams{
			RunID:    in.RunID,
			ActionID: in.ActionID.String(),
		})
		if err == nil {
			result = ChangeResult{Status: run.Status, Seq: &seq}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check action_id: %w", err)
		}

		// 4. Already there? Nothing happened, so nothing is logged.
		if run.Status == t.to {
			result = ChangeResult{Status: run.Status, Seq: nil}
			return nil
		}

		// 5. Finished runs can't change.
		if isFinished(run.Status) || !slices.Contains(t.from, run.Status) {
			return ErrRunFinished
		}

		// 6. Change the state and record it, in the same transaction.
		if err := q.SetRunStatus(ctx, db.SetRunStatusParams{ID: in.RunID, Status: t.to}); err != nil {
			return fmt.Errorf("set status: %w", err)
		}
		payload := map[string]any{
			"action_id": in.ActionID.String(),
			"by":        map[string]string{"role": in.ByRole},
		}
		if in.Action == ActionCancel {
			payload["abandoned_step"] = nil // no steps yet; Week 2a fills this in
		}
		ev, err := events.Append(ctx, q, in.RunID, t.event,
			events.Actor{Kind: "user", ID: in.ByRole}, payload)
		if err != nil {
			return err
		}
		result = ChangeResult{Status: t.to, Seq: &ev.Seq}
		return nil
	})
	return result, err
}