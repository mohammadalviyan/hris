// Package platform holds the shared building blocks every binary needs:
// configuration from the environment, the JSON logger, the PostgreSQL pool
// and the transaction helper.
package platform

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
)

// Config is the runtime configuration read from environment variables.
type Config struct {
	// HTTPAddr is the listen address of the API server (HTTP_ADDR).
	HTTPAddr string
	// DatabaseURL is the connection string for the application role
	// hris_app, which is not the schema owner and cannot bypass RLS
	// (DATABASE_URL).
	DatabaseURL string
	// LogLevel is the minimum level written by the logger (LOG_LEVEL).
	LogLevel slog.Level
	// TenantBaseURL is the web app origin without a tenant subdomain
	// (TENANT_BASE_URL). Tenants live at {slug}.<its host>; its hostname is
	// the base domain the tenant middleware resolves against.
	TenantBaseURL *url.URL
	// FieldEncryptionMasterKey wraps each tenant's data key
	// (FIELD_ENCRYPTION_MASTER_KEY, base64 of 32 bytes).
	FieldEncryptionMasterKey []byte
	// FieldEncryptionMasterKeyID names the master key in wrapped keys
	// (FIELD_ENCRYPTION_MASTER_KEY_ID).
	FieldEncryptionMasterKeyID string
}

// Default values for optional variables.
const (
	DefaultHTTPAddr                   = ":8081"
	DefaultLogLevel                   = slog.LevelInfo
	DefaultTenantBaseURL              = "http://localhost:5173"
	DefaultFieldEncryptionMasterKeyID = "local:v1"
)

// LookupFunc reads one environment variable. os.LookupEnv satisfies it.
type LookupFunc func(key string) (string, bool)

// LoadConfig reads the configuration through lookup. It reports every
// missing or invalid variable at once so a misconfigured deploy fails with
// one complete message.
func LoadConfig(lookup LookupFunc) (Config, error) {
	cfg := Config{
		HTTPAddr: DefaultHTTPAddr,
		LogLevel: DefaultLogLevel,
	}
	var errs []error

	if v, ok := nonEmpty(lookup, "HTTP_ADDR"); ok {
		cfg.HTTPAddr = v
	}

	if v, ok := nonEmpty(lookup, "DATABASE_URL"); ok {
		cfg.DatabaseURL = v
	} else {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}

	if v, ok := nonEmpty(lookup, "LOG_LEVEL"); ok {
		level, err := ParseLogLevel(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
		} else {
			cfg.LogLevel = level
		}
	}

	base := DefaultTenantBaseURL
	if v, ok := nonEmpty(lookup, "TENANT_BASE_URL"); ok {
		base = v
	}
	if u, err := ParseTenantBaseURL(base); err != nil {
		errs = append(errs, err)
	} else {
		cfg.TenantBaseURL = u
	}

	cfg.FieldEncryptionMasterKeyID = DefaultFieldEncryptionMasterKeyID
	if v, ok := nonEmpty(lookup, "FIELD_ENCRYPTION_MASTER_KEY_ID"); ok {
		cfg.FieldEncryptionMasterKeyID = v
	}
	if v, ok := nonEmpty(lookup, "FIELD_ENCRYPTION_MASTER_KEY"); !ok {
		errs = append(errs, errors.New("FIELD_ENCRYPTION_MASTER_KEY is required"))
	} else if key, err := fieldcrypt.ParseMasterKey(v); err != nil {
		errs = append(errs, fmt.Errorf("FIELD_ENCRYPTION_MASTER_KEY: %w", err))
	} else {
		cfg.FieldEncryptionMasterKey = key
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("load config: %w", err)
	}
	return cfg, nil
}

// ParseTenantBaseURL parses TENANT_BASE_URL: an http or https origin with no
// path, such as http://localhost:5173.
func ParseTenantBaseURL(s string) (*url.URL, error) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || strings.Trim(u.Path, "/") != "" {
		return nil, fmt.Errorf("TENANT_BASE_URL %q: want an origin such as %s", s, DefaultTenantBaseURL)
	}
	return u, nil
}

// ParseLogLevel accepts debug, info, warn or error, case-insensitive.
func ParseLogLevel(s string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("unknown level %q, want debug, info, warn or error", s)
	}
}

func nonEmpty(lookup LookupFunc, key string) (string, bool) {
	v, ok := lookup(key)
	v = strings.TrimSpace(v)
	return v, ok && v != ""
}
