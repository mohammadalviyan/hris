// Command api serves the HRIS HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mohammadalviyan/hris/backend/internal/auth"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/mailer"
	"github.com/mohammadalviyan/hris/backend/internal/org"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/tenant"
)

const (
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 30 * time.Second
	writeTimeout      = 60 * time.Second
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 20 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx)
	stop()
	if err != nil {
		// The logger may not exist yet (config errors), so log through a
		// fresh JSON handler.
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("api stopped",
			slog.String("service", "api"), slog.Any("error", err))
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	cfg, err := platform.LoadConfig(os.LookupEnv)
	if err != nil {
		return err
	}
	log := platform.NewLogger(os.Stdout, cfg.LogLevel, "api")

	pool, err := platform.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	wrapper, err := fieldcrypt.NewLocalWrapper(cfg.FieldEncryptionMasterKeyID, cfg.FieldEncryptionMasterKey)
	if err != nil {
		return err
	}
	mail, err := mailer.New(cfg.Email, log)
	if err != nil {
		return err
	}
	keys := fieldcrypt.NewKeyring(wrapper)
	authSvc := auth.NewService(pool, keys, mail, cfg.TenantBaseURL, log)
	defer authSvc.Wait()
	// HRIS-008 adds org.WithActiveEmployeeCounter and org.WithChartSource
	// (and auth.WithManagerResolver above) once employee_jobs exists.
	orgSvc := org.NewService(pool, keys)

	handler, err := newRouter(log, tenant.NewResolver(pool), cfg.TenantBaseURL.Hostname(),
		auth.NewHandler(authSvc), org.NewHandler(orgSvc))
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}

	serveErr := make(chan error, 1)
	go func() {
		log.Info("api listening", slog.String("addr", cfg.HTTPAddr))
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("serve http: %w", err)
	case <-ctx.Done():
	}

	log.Info("api shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http: %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve http: %w", err)
	}
	log.Info("api stopped")
	return nil
}
