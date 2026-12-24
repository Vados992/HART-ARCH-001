package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Vados992/HART-ARCH-001/internal/analytics"
	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/Vados992/HART-ARCH-001/internal/store"
	"github.com/google/uuid"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	subject := strings.TrimSpace(os.Getenv("HART_ANALYTICS_SUBJECT"))
	if dsn == "" || subject == "" {
		logger.Error("DATABASE_URL and HART_ANALYTICS_SUBJECT are required")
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
		logger.Error("analytics workload identity is not provisioned")
		os.Exit(1)
	}
	if !analytics.ValidServiceIdentity(subject, userID, tenantID) {
		logger.Error("invalid analytics workload identity")
		os.Exit(1)
	}
	if !store.WorkloadAllowed(ctx, pool, "hart_analytics", tenantID, release) {
		logger.Error("workload suspended")
		os.Exit(1)
	}
	verified := authz.VerifiedContext{SubjectID: userID, TenantID: tenantID, ExternalSubject: subject, Purpose: "administration", Action: "aggregate_support_cases", RequestID: uuid.NewString()}
	count, err := analytics.AggregateSupportCases(ctx, pool, verified)
	if err != nil {
		logger.Error("aggregation failed")
		os.Exit(1)
	}
	logger.Info("tenant aggregate refresh complete", "metric_groups", count)
}
