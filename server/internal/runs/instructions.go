// server/internal/runs/instructions.go
package runs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devanshdhanuka14/huddle/server/internal/events"
	"github.com/devanshdhanuka14/huddle/server/internal/store"
	"github.com/devanshdhanuka14/huddle/server/internal/store/db"
)

// Instruction limits (plan Section 3).
const (
	maxInstructionChars  = 1000
	maxInstructionsPerRun = 25
	maxInstructionTotal  = 6000
	maxAuthorChars       = 50
)

var (
	ErrRunNotFound        = errors.New("run not found")
	ErrRunFinished        = errors.New("run has finished; fork from an earlier step instead")
	ErrInvalidInstruction = errors.New("text must be 1 to 1000 characters")
	ErrInvalidAuthor      = errors.New("author_name must be 1 to 50 characters")
	ErrInstructionLimit   = errors.New("this run already has 25 instructions")
	ErrInstructionBudget  = errors.New("instructions on this run would exceed 6000 characters in total")
)

type InstructionInput struct {
	RunID      uuid.UUID
	ActionID   uuid.UUID
	Text       string
	AuthorName string
	AuthorRole string
}

// InstructionResult is the event's seq. Created is false for a retry.
type InstructionResult struct {
	Seq     int64
	Created bool
}

// AddInstruction stores an editor's instruction as the run's next event.
// A repeated action_id returns the original seq instead of storing it twice.
func AddInstruction(ctx context.Context, pool *pgxpool.Pool, in InstructionInput) (InstructionResult, error) {
	// 1. Validate the input (no database needed).
	text := strings.TrimSpace(in.Text)
	textLen := utf8.RuneCountInString(text)
	if textLen < 1 || textLen > maxInstructionChars {
		return InstructionResult{}, ErrInvalidInstruction
	}
	author := strings.TrimSpace(in.AuthorName)
	if n := utf8.RuneCountInString(author); n < 1 || n > maxAuthorChars {
		return InstructionResult{}, ErrInvalidAuthor
	}

	var result InstructionResult
	err := store.InTx(ctx, pool, func(q *db.Queries) error {
		// 2. Lock the run's row: concurrent senders on this run now take turns.
		run, err := q.LockRun(ctx, in.RunID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRunNotFound
		}
		if err != nil {
			return fmt.Errorf("lock run: %w", err)
		}

		// 3. Retry? Return the original seq.
		seq, err := q.GetEventSeqByActionID(ctx, db.GetEventSeqByActionIDParams{
			RunID:    in.RunID,
			ActionID: in.ActionID.String(),
		})
		if err == nil {
			result = InstructionResult{Seq: seq, Created: false}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("check action_id: %w", err)
		}

		// 4. Finished runs take no new instructions.
		if isFinished(run.Status) {
			return ErrRunFinished
		}

		// 5. Per-run limits, counted while we hold the lock.
		stats, err := q.InstructionStats(ctx, in.RunID)
		if err != nil {
			return fmt.Errorf("count instructions: %w", err)
		}
		if stats.Count >= maxInstructionsPerRun {
			return ErrInstructionLimit
		}
		if int(stats.TotalChars)+textLen > maxInstructionTotal {
			return ErrInstructionBudget
		}

		// 6. Store it with the next seq.
		ev, err := events.Append(ctx, q, in.RunID, events.InstructionReceived,
			events.Actor{Kind: "user", Name: author},
			map[string]any{
				"action_id": in.ActionID.String(),
				"author":    map[string]string{"name": author, "role": in.AuthorRole},
				"text":      text,
			})
		if err != nil {
			return err
		}
		result = InstructionResult{Seq: ev.Seq, Created: true}
		return nil
	})
	return result, err
}

// isFinished reports whether a run is in a terminal state.
func isFinished(status string) bool {
	switch status {
	case "completed", "failed", "cancelled":
		return true
	}
	return false
}