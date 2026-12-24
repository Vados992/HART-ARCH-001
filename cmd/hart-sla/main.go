package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/Vados992/HART-ARCH-001/internal/connectors"
	"github.com/Vados992/HART-ARCH-001/internal/deadlines"
	"github.com/Vados992/HART-ARCH-001/internal/push"
	"github.com/Vados992/HART-ARCH-001/internal/store"
	"github.com/google/uuid"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	subject := strings.TrimSpace(os.Getenv("HART_SLA_SUBJECT"))
	if dsn == "" || subject == "" {
		logger.Error("DATABASE_URL and HART_SLA_SUBJECT are required")
		os.Exit(1)
	}
	release, valid := store.WorkloadConfig(dsn)
	if !valid {
		logger.Error("workload configuration rejected")
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	pool, err := store.Open(ctx, dsn)
	if err != nil {
		logger.Error("database connection failed")
		os.Exit(1)
	}
	defer pool.Close()
	var userID, tenantID string
	if err := pool.QueryRow(ctx, `SELECT user_id::text,tenant_id::text FROM authz.identities WHERE subject=$1 AND active=true`, subject).Scan(&userID, &tenantID); err != nil {
		logger.Error("deadline workload identity is not provisioned")
		os.Exit(1)
	}
	if !store.WorkloadAllowed(ctx, pool, "hart_runtime", tenantID, release) {
		logger.Error("workload suspended")
		os.Exit(1)
	}
	verified := authz.VerifiedContext{SubjectID: userID, TenantID: tenantID, ExternalSubject: subject, Purpose: "case_management", Action: "check_deadlines", RequestID: uuid.NewString()}
	count, err := deadlines.Sweep(ctx, pool, verified)
	if err != nil {
		logger.Error("deadline sweep failed")
		os.Exit(1)
	}
	logger.Info("tenant deadline sweep complete", "alerts", count)

	pushErr := push.Run(ctx, pool, verified)
	if pushErr != nil {
		logger.Error("phone notification sweep failed")
	}
	gateway, err := connectors.OperatorAlerts(tenantID)
	if err != nil {
		logger.Error("operator relay configuration denied")
		os.Exit(1)
	}
	if gateway == nil {
		if pushErr != nil {
			os.Exit(1)
		}
		return
	}
	sent := 0
	for sent < 10 {
		ok, err := deadlines.DispatchOne(ctx, pool, verified, gateway)
		if err != nil {
			logger.Error("operator reminder dispatch failed")
			os.Exit(1)
		}
		if !ok {
			break
		}
		sent++
	}
	logger.Info("operator relay sweep complete", "acknowledged", sent)
	if pushErr != nil {
		os.Exit(1)
	}
}
