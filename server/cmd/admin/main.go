// server/cmd/admin/main.go
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/google/uuid"

	"github.com/devanshdhanuka14/huddle/server/internal/auth"
	"github.com/devanshdhanuka14/huddle/server/internal/config"
	"github.com/devanshdhanuka14/huddle/server/internal/store"
	"github.com/devanshdhanuka14/huddle/server/internal/store/db"
)

func main() {
	label := flag.String("label", "", "who this code is for, e.g. riya")
	tokenCap := flag.Int64("cap", 1_000_000, "daily token cap for this code")
	flag.Parse()

	if err := run(*label, *tokenCap); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(label string, tokenCap int64) error {
	if label == "" {
		return errors.New("-label is required")
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx := context.Background()
	pool, err := store.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	code := auth.NewInviteCode()

	err = db.New(pool).CreateInviteCode(ctx, db.CreateInviteCodeParams{
		ID:            id,
		CodeHash:      auth.Hash(code),
		Label:         label,
		DailyTokenCap: tokenCap,
	})
	if err != nil {
		return fmt.Errorf("save invite code: %w", err)
	}

	fmt.Printf("Invite code for %q (shown once, save it now): %s\n", label, code)
	return nil
}