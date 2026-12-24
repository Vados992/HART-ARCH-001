package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/auth"
	"github.com/Vados992/HART-ARCH-001/internal/config"
	"github.com/Vados992/HART-ARCH-001/internal/connectors"
	"github.com/Vados992/HART-ARCH-001/internal/httpapi"
	"github.com/Vados992/HART-ARCH-001/internal/store"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("configuration error")
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	db, err := store.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database startup failed")
		os.Exit(1)
	}
	defer db.Close()
	var fields *httpapi.FieldKeys
	if cfg.Environment == "production" || cfg.Environment == "staging" {
		fields, err = httpapi.LoadFieldKeys(os.Getenv("HART_FIELD_KEYS"), os.Getenv("HART_FIELD_KEY_ID"), os.Getenv("HART_FIELD_PREVIOUS"))
		if err != nil {
			logger.Error("field protection keys unavailable")
			os.Exit(1)
		}
		var safe bool
		if err := db.QueryRow(ctx, `SELECT authz.runtime_safe()`).Scan(&safe); err != nil || !safe {
			logger.Error("restricted runtime database role required")
			os.Exit(1)
		}
	} else {
		migrationDSN := cfg.MigrationDatabaseURL
		if migrationDSN == "" {
			migrationDSN = cfg.DatabaseURL
		}
		migrationDB, openErr := store.Open(ctx, migrationDSN)
		if openErr != nil {
			logger.Error("migration database connection failed")
			os.Exit(1)
		}
		if migrateErr := store.Migrate(ctx, migrationDB); migrateErr != nil {
			logger.Error("migration failed")
			migrationDB.Close()
			os.Exit(1)
		}
		migrationDB.Close()
	}
	verifier := auth.NewIntrospector(cfg, &http.Client{Timeout: 5 * time.Second})
	handler := httpapi.NewWithProtection(db, verifier, connectors.FromEnv(), logger, cfg.CORSOrigin, fields, cfg.Release)
	srv := &http.Server{MaxHeaderBytes: 16 << 10, Addr: ":" + cfg.Port, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		logger.Info("HART API listening", "port", cfg.Port, "environment", cfg.Environment)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error")
			cancel()
		}
	}()
	<-ctx.Done()
	shutdown, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()
	if err := srv.Shutdown(shutdown); err != nil {
		logger.Error("shutdown failed")
	}
}
