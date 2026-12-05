// Package platform holds the shared building blocks every binary needs:
// configuration from the environment, the JSON logger, the PostgreSQL pool
// and the transaction helper.
package platform

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"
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
}

// Default values for optional variables.
const (
	DefaultHTTPAddr = ":8081"
	DefaultLogLevel = slog.LevelInfo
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

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("load config: %w", err)
	}
	return cfg, nil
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
