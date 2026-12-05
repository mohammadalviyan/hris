// Command worker runs background jobs (payroll runs, payslip PDFs, email,
// leave accrual). River is wired in once the first job lands; until then the
// worker only checks its configuration and database, then waits for a stop
// signal.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/mohammadalviyan/hris/backend/internal/platform"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx)
	stop()
	if err != nil {
		// The logger may not exist yet (config errors), so log through a
		// fresh JSON handler.
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("worker stopped",
			slog.String("service", "worker"), slog.Any("error", err))
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := platform.LoadConfig(os.LookupEnv)
	if err != nil {
		return err
	}
	log := platform.NewLogger(os.Stdout, cfg.LogLevel, "worker")

	pool, err := platform.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	log.Info("worker started")
	<-ctx.Done()
	log.Info("worker stopped")
	return nil
}
