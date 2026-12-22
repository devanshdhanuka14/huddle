// server/internal/runs/runs_test.go
package runs

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/devanshdhanuka14/huddle/server/internal/auth"
	"github.com/devanshdhanuka14/huddle/server/internal/events"
	"github.com/devanshdhanuka14/huddle/server/internal/store"
	"github.com/devanshdhanuka14/huddle/server/internal/store/db"
)

// testPool connects to the database in DATABASE_URL, or skips the test if it isn't set.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set; skipping database test")
	}
	pool, err := store.NewPool(context.Background(), url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

// newTestRun makes a fresh invite code and run, so each test starts clean. The run starts at seq 1.
func newTestRun(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	ctx := context.Background()

	code := auth.NewInviteCode()
	inviteID, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	err = db.New(pool).CreateInviteCode(ctx, db.CreateInviteCodeParams{
		ID: inviteID, CodeHash: auth.Hash(code), Label: "test", DailyTokenCap: 1_000_000,
	})
	if err != nil {
		t.Fatalf("create invite code: %v", err)
	}

	res, err := Create(ctx, pool, []byte("test-secret-that-is-at-least-32-chars"), CreateInput{
		InviteCode: code, ClientRequestID: uuid.New(), Goal: "test goal",
	})
	if err != nil {
		t.Fatalf("create run: %v", err)
	}
	return res.Run.ID
}

// Test 1: many appends to one run at the same moment still give seqs 1, 2, 3… with no gaps.
func TestConcurrentAppendsAreGapFree(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	runID := newTestRun(t, pool) // seq 1 = run_created

	const n = 50
	var wg sync.WaitGroup
	errs := make(chan error, n)

	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() { // 50 of these run at the same time
			defer wg.Done()
			errs <- store.InTx(ctx, pool, func(q *db.Queries) error {
				_, err := events.Append(ctx, q, runID, events.InstructionReceived,
					events.Actor{Kind: "system"}, map[string]any{"i": i})
				return err
			})
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("append failed: %v", err)
		}
	}

	rows, err := db.New(pool).ListEventsAfter(ctx, db.ListEventsAfterParams{RunID: runID, Seq: 0, Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != n+1 {
		t.Fatalf("got %d events, want %d", len(rows), n+1)
	}
	for i, e := range rows {
		if e.Seq != int64(i+1) {
			t.Fatalf("event %d has seq %d, want %d (gap or duplicate)", i, e.Seq, i+1)
		}
	}
	run, err := db.New(pool).GetRun(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if run.LastSeq != n+1 {
		t.Fatalf("last_seq = %d, want %d", run.LastSeq, n+1)
	}
}

// Test 2: the same instruction sent 10 times at once is stored exactly once.
func TestRetriedInstructionStoredOnce(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	runID := newTestRun(t, pool)

	in := InstructionInput{
		RunID:      runID,
		ActionID:   uuid.New(), // the same action_id for every attempt
		Text:       "only 16 GB RAM",
		AuthorName: "riya",
		AuthorRole: auth.RoleEditor,
	}

	const tries = 10
	var wg sync.WaitGroup
	results := make(chan InstructionResult, tries)
	errs := make(chan error, tries)

	for range tries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := AddInstruction(ctx, pool, in)
			results <- res
			errs <- err
		}()
	}
	wg.Wait()
	close(results)
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("AddInstruction failed: %v", err)
		}
	}
	created := 0
	var seq int64
	for res := range results {
		if res.Created {
			created++
		}
		if seq == 0 {
			seq = res.Seq
		} else if res.Seq != seq {
			t.Fatalf("attempts got different seqs: %d and %d", seq, res.Seq)
		}
	}
	if created != 1 {
		t.Fatalf("%d attempts said 'created', want exactly 1", created)
	}

	stats, err := db.New(pool).InstructionStats(ctx, runID)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Count != 1 {
		t.Fatalf("stored %d instructions, want 1", stats.Count)
	}
}