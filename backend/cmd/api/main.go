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

	"github.com/mohammadalviyan/hris/backend/internal/attendance"
	"github.com/mohammadalviyan/hris/backend/internal/auth"
	"github.com/mohammadalviyan/hris/backend/internal/employee"
	"github.com/mohammadalviyan/hris/backend/internal/facematch"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/mailer"
	"github.com/mohammadalviyan/hris/backend/internal/org"
	"github.com/mohammadalviyan/hris/backend/internal/platform"
	"github.com/mohammadalviyan/hris/backend/internal/storage"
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
	// The employee directory answers the reporting line (Atasan), the
	// active employee counts before org deletes and the org chart.
	dir := employee.NewDirectory()
	authSvc := auth.NewService(pool, keys, mail, cfg.TenantBaseURL, log, auth.WithManagerResolver(dir))
	defer authSvc.Wait()
	orgSvc := org.NewService(pool, keys, org.WithActiveEmployeeCounter(dir), org.WithChartSource(dir))
	// Import commits run in the background under a lease: one cut short by
	// shutdown is resumed by the next commit call (HRIS-012).
	employeeOpts := []employee.Option{employee.WithLogger(log)}
	if store, err := newStorage(ctx, cfg, log); err != nil {
		return err
	} else if store != nil {
		employeeOpts = append(employeeOpts, employee.WithStorage(store))
	}
	// Face enrollment (HRIS-015): FACEMATCH_PROVIDER, the fake only in
	// development (config loading refuses it elsewhere). The employee
	// detail asks the face directory for the face_not_enrolled warning.
	face, err := facematch.New(cfg.FaceMatchProvider, cfg.AppEnv)
	if err != nil {
		return err
	}
	if face == nil {
		log.Warn("face matching not configured: face enrollment is off")
	}
	employeeOpts = append(employeeOpts, employee.WithFaceStatus(attendance.NewFaceDirectory()))
	employeeSvc := employee.NewService(pool, keys, employeeOpts...)
	attendanceSvc := attendance.NewService(pool, attendance.WithFaceMatch(keys, face), attendance.WithLogger(log))

	handler, err := newRouter(log, tenant.NewResolver(pool), cfg.TenantBaseURL.Hostname(),
		auth.NewHandler(authSvc), org.NewHandler(orgSvc), employee.NewHandler(employeeSvc), attendance.NewHandler(attendanceSvc))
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

// newStorage returns the object storage client, or nil when S3_ENDPOINT is
// unset (file endpoints then answer 503). In development it creates the
// bucket; a storage that is down only logs a warning so the API still
// starts.
func newStorage(ctx context.Context, cfg platform.Config, log *slog.Logger) (*storage.Client, error) {
	if cfg.Storage == nil {
		log.Warn("object storage not configured: employee uploads are off")
		return nil, nil
	}
	st := cfg.Storage
	client, err := storage.New(storage.Config{
		Endpoint: st.Endpoint, PublicEndpoint: st.PublicEndpoint, Region: st.Region,
		Bucket: st.Bucket, AccessKeyID: st.AccessKeyID, SecretKey: st.SecretKey,
	})
	if err != nil {
		return nil, err
	}
	if cfg.IsDevelopment() {
		if err := client.EnsureBucket(ctx); err != nil {
			log.Warn("object storage bucket not ready", slog.String("bucket", st.Bucket), slog.Any("error", err))
		}
	}
	return client, nil
}
