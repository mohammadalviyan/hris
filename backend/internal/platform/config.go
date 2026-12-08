// Package platform holds the shared building blocks every binary needs:
// configuration from the environment, the JSON logger, the PostgreSQL pool
// and the transaction helper.
package platform

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"

	"github.com/mohammadalviyan/hris/backend/internal/facematch"
	"github.com/mohammadalviyan/hris/backend/internal/fieldcrypt"
	"github.com/mohammadalviyan/hris/backend/internal/mailer"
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
	// AppEnv is the deployment environment (APP_ENV): "development" or
	// "production". Development-only behavior, such as logging email links
	// while email is off, checks IsDevelopment.
	AppEnv string
	// Email configures internal/mailer (EMAIL_ENABLED, SMTP_ADDR,
	// EMAIL_FROM). Development is derived from AppEnv.
	Email mailer.Config
	// Storage is the S3-compatible object storage for employee files
	// (S3_*); nil when S3_ENDPOINT is unset, which turns file uploads off.
	Storage *StorageConfig
	// FaceMatchProvider names the face matching provider
	// (FACEMATCH_PROVIDER, internal/facematch). Empty turns face enrollment
	// off; "fake" is refused unless APP_ENV is development.
	FaceMatchProvider string
}

// StorageConfig configures internal/storage. Production storage must sit
// in an Indonesian region (CLAUDE.md rule 6).
type StorageConfig struct {
	// Endpoint is where the server reaches the storage (S3_ENDPOINT).
	Endpoint *url.URL
	// PublicEndpoint is the origin in presigned URLs for browsers
	// (S3_PUBLIC_ENDPOINT, default Endpoint).
	PublicEndpoint *url.URL
	// Region (S3_REGION, default ap-southeast-3, Jakarta).
	Region string
	// Bucket (S3_BUCKET), AccessKeyID (S3_ACCESS_KEY_ID) and SecretKey
	// (S3_SECRET_ACCESS_KEY) are required with S3_ENDPOINT.
	Bucket      string
	AccessKeyID string
	SecretKey   string
}

// IsDevelopment reports whether APP_ENV is development.
func (c Config) IsDevelopment() bool { return c.AppEnv == EnvDevelopment }

// Default values for optional variables.
const (
	DefaultHTTPAddr                   = ":8081"
	DefaultLogLevel                   = slog.LevelInfo
	DefaultTenantBaseURL              = "http://localhost:5173"
	DefaultFieldEncryptionMasterKeyID = "local:v1"
	DefaultSMTPAddr                   = "localhost:1025"
	DefaultEmailFrom                  = "HRIS <no-reply@hris.localhost>"
	DefaultStorageRegion              = "ap-southeast-3"
)

// APP_ENV values. Unset means production, so a deploy that forgets the
// variable never logs development details.
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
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

	cfg.AppEnv = EnvProduction
	if v, ok := nonEmpty(lookup, "APP_ENV"); ok {
		switch v {
		case EnvDevelopment, EnvProduction:
			cfg.AppEnv = v
		default:
			errs = append(errs, fmt.Errorf("APP_ENV %q: want %s or %s", v, EnvDevelopment, EnvProduction))
		}
	}

	cfg.Email = mailer.Config{SMTPAddr: DefaultSMTPAddr, From: DefaultEmailFrom}
	if v, ok := nonEmpty(lookup, "EMAIL_ENABLED"); ok {
		enabled, err := strconv.ParseBool(v)
		if err != nil {
			errs = append(errs, fmt.Errorf("EMAIL_ENABLED %q: want true or false", v))
		}
		cfg.Email.Enabled = enabled
	}
	if v, ok := nonEmpty(lookup, "SMTP_ADDR"); ok {
		cfg.Email.SMTPAddr = v
	}
	if v, ok := nonEmpty(lookup, "EMAIL_FROM"); ok {
		cfg.Email.From = v
	}
	cfg.Email.Development = cfg.IsDevelopment()

	if v, ok := nonEmpty(lookup, "FACEMATCH_PROVIDER"); ok {
		cfg.FaceMatchProvider = v
	}
	if err := facematch.Check(cfg.FaceMatchProvider, cfg.AppEnv); err != nil {
		errs = append(errs, fmt.Errorf("FACEMATCH_PROVIDER: %w", err))
	}

	if st, serrs := loadStorage(lookup); len(serrs) > 0 {
		errs = append(errs, serrs...)
	} else {
		cfg.Storage = st
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("load config: %w", err)
	}
	return cfg, nil
}

// loadStorage reads the S3_* variables; nil without S3_ENDPOINT.
func loadStorage(lookup LookupFunc) (*StorageConfig, []error) {
	endpoint, ok := nonEmpty(lookup, "S3_ENDPOINT")
	if !ok {
		return nil, nil
	}
	var errs []error
	parse := func(key, v string) *url.URL {
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || strings.Trim(u.Path, "/") != "" {
			errs = append(errs, fmt.Errorf("%s %q: want an origin such as http://localhost:9000", key, v))
			return nil
		}
		return u
	}
	st := &StorageConfig{Endpoint: parse("S3_ENDPOINT", endpoint), Region: DefaultStorageRegion}
	if v, ok := nonEmpty(lookup, "S3_PUBLIC_ENDPOINT"); ok {
		st.PublicEndpoint = parse("S3_PUBLIC_ENDPOINT", v)
	}
	if v, ok := nonEmpty(lookup, "S3_REGION"); ok {
		st.Region = v
	}
	for _, f := range []struct {
		key string
		dst *string
	}{{"S3_BUCKET", &st.Bucket}, {"S3_ACCESS_KEY_ID", &st.AccessKeyID}, {"S3_SECRET_ACCESS_KEY", &st.SecretKey}} {
		if v, ok := nonEmpty(lookup, f.key); ok {
			*f.dst = v
		} else {
			errs = append(errs, fmt.Errorf("%s is required with S3_ENDPOINT", f.key))
		}
	}
	return st, errs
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
