package main

import (
	"context"
	"github.com/Vados992/HART-ARCH-001/internal/config"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Vados992/HART-ARCH-001/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	dsn := os.Getenv("MIGRATIONS_DATABASE_URL")
	if dsn == "" || ((os.Getenv("APP_ENV") == "production" || os.Getenv("APP_ENV") == "staging") && !config.VerifiedDB(dsn)) {
		logger.Error("MIGRATIONS_DATABASE_URL is required")
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db, err := store.Open(ctx, dsn)
	if err != nil {
		logger.Error("migration database connection failed")
		os.Exit(1)
	}
	defer db.Close()
	if err := store.Migrate(ctx, db); err != nil {
		logger.Error("migration failed")
		os.Exit(1)
	}
	logger.Info("database migrations completed")
}
