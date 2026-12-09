// server/cmd/server/main.go
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/devanshdhanuka14/huddle/server/internal/api"
	"github.com/devanshdhanuka14/huddle/server/internal/config"
	"github.com/devanshdhanuka14/huddle/server/internal/store"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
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

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           api.New(pool, cfg.TokenSecret).Routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	fmt.Println("listening on", cfg.HTTPAddr)
	return srv.ListenAndServe()
}