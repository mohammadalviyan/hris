package platform_test

import (
	"log/slog"
	"maps"
	"strings"
	"testing"

	"github.com/mohammadalviyan/hris/backend/internal/platform"
)

func lookupFrom(env map[string]string) platform.LookupFunc {
	return func(key string) (string, bool) {
		v, ok := env[key]
		return v, ok
	}
}

// testMasterKey is base64 of 32 zero bytes.
const testMasterKey = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

// requiredEnv returns the required variables plus extra.
func requiredEnv(extra map[string]string) map[string]string {
	env := map[string]string{
		"DATABASE_URL":                "postgres://app@db/hris",
		"FIELD_ENCRYPTION_MASTER_KEY": testMasterKey,
	}
	maps.Copy(env, extra)
	return env
}

func TestLoadConfig(t *testing.T) {
	type want struct {
		httpAddr, databaseURL, tenantBaseURL, keyID string
		logLevel                                    slog.Level
	}
	defaults := want{
		httpAddr:      ":8081",
		databaseURL:   "postgres://app@db/hris",
		tenantBaseURL: "http://localhost:5173",
		keyID:         "local:v1",
		logLevel:      slog.LevelInfo,
	}
	tests := []struct {
		name    string
		env     map[string]string
		want    want
		wantErr []string
	}{
		{name: "defaults", env: requiredEnv(nil), want: defaults},
		{
			name: "overrides",
			env: requiredEnv(map[string]string{
				"HTTP_ADDR":                      "127.0.0.1:9090",
				"LOG_LEVEL":                      "DEBUG",
				"TENANT_BASE_URL":                "https://hris.example.id",
				"FIELD_ENCRYPTION_MASTER_KEY_ID": "kms:v2",
			}),
			want: want{
				httpAddr:      "127.0.0.1:9090",
				databaseURL:   "postgres://app@db/hris",
				tenantBaseURL: "https://hris.example.id",
				keyID:         "kms:v2",
				logLevel:      slog.LevelDebug,
			},
		},
		{
			name: "blank values fall back to defaults",
			env: requiredEnv(map[string]string{
				"HTTP_ADDR":       "  ",
				"LOG_LEVEL":       "",
				"TENANT_BASE_URL": " ",
			}),
			want: defaults,
		},
		{
			name:    "missing required variables",
			env:     map[string]string{},
			wantErr: []string{"DATABASE_URL is required", "FIELD_ENCRYPTION_MASTER_KEY is required"},
		},
		{
			name: "reports every problem at once",
			env: map[string]string{
				"LOG_LEVEL":                   "verbose",
				"TENANT_BASE_URL":             "localhost:5173/app",
				"FIELD_ENCRYPTION_MASTER_KEY": "c2hvcnQ=",
			},
			wantErr: []string{
				"DATABASE_URL is required",
				`LOG_LEVEL: unknown level "verbose"`,
				`TENANT_BASE_URL "localhost:5173/app"`,
				"FIELD_ENCRYPTION_MASTER_KEY: fieldcrypt: master key has 5 bytes, want 32",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := platform.LoadConfig(lookupFrom(tc.env))
			if len(tc.wantErr) > 0 {
				if err == nil {
					t.Fatalf("LoadConfig() error = nil, want %q", tc.wantErr)
				}
				for _, want := range tc.wantErr {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("LoadConfig() error = %q, want it to contain %q", err, want)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadConfig() error = %v", err)
			}
			gotWant := want{
				httpAddr:      got.HTTPAddr,
				databaseURL:   got.DatabaseURL,
				tenantBaseURL: got.TenantBaseURL.String(),
				keyID:         got.FieldEncryptionMasterKeyID,
				logLevel:      got.LogLevel,
			}
			if gotWant != tc.want {
				t.Errorf("LoadConfig() = %+v, want %+v", gotWant, tc.want)
			}
			if len(got.FieldEncryptionMasterKey) != 32 {
				t.Errorf("master key has %d bytes, want 32", len(got.FieldEncryptionMasterKey))
			}
		})
	}
}

func TestParseTenantBaseURL(t *testing.T) {
	for in, wantOK := range map[string]bool{
		"http://localhost:5173":    true,
		"https://hris.example.id":  true,
		"https://hris.example.id/": true,
		"localhost:5173":           false,
		"ftp://localhost":          false,
		"http://localhost/app":     false,
		"http://":                  false,
	} {
		_, err := platform.ParseTenantBaseURL(in)
		if (err == nil) != wantOK {
			t.Errorf("ParseTenantBaseURL(%q) error = %v, want ok %v", in, err, wantOK)
		}
	}
}

func TestParseLogLevel(t *testing.T) {
	tests := []struct {
		in      string
		want    slog.Level
		wantErr bool
	}{
		{in: "debug", want: slog.LevelDebug},
		{in: "Info", want: slog.LevelInfo},
		{in: " warn ", want: slog.LevelWarn},
		{in: "ERROR", want: slog.LevelError},
		{in: "trace", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			got, err := platform.ParseLogLevel(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseLogLevel(%q) error = %v, wantErr %v", tc.in, err, tc.wantErr)
			}
			if !tc.wantErr && got != tc.want {
				t.Errorf("ParseLogLevel(%q) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestLoadConfigEmailAndEnv(t *testing.T) {
	cfg, err := platform.LoadConfig(lookupFrom(requiredEnv(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AppEnv != platform.EnvProduction || cfg.IsDevelopment() {
		t.Errorf("default APP_ENV = %q, want production", cfg.AppEnv)
	}
	if cfg.Email.Enabled || cfg.Email.Development || cfg.Email.SMTPAddr != platform.DefaultSMTPAddr || cfg.Email.From != platform.DefaultEmailFrom {
		t.Errorf("default email = %+v", cfg.Email)
	}

	cfg, err = platform.LoadConfig(lookupFrom(requiredEnv(map[string]string{
		"APP_ENV": "development", "EMAIL_ENABLED": "true", "SMTP_ADDR": "mail:25", "EMAIL_FROM": "HRIS <a@b.id>",
	})))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.IsDevelopment() || !cfg.Email.Enabled || !cfg.Email.Development || cfg.Email.SMTPAddr != "mail:25" || cfg.Email.From != "HRIS <a@b.id>" {
		t.Errorf("config = %+v", cfg.Email)
	}

	_, err = platform.LoadConfig(lookupFrom(requiredEnv(map[string]string{"APP_ENV": "staging", "EMAIL_ENABLED": "kadang"})))
	if err == nil || !strings.Contains(err.Error(), "APP_ENV") || !strings.Contains(err.Error(), "EMAIL_ENABLED") {
		t.Errorf("error = %v, want both APP_ENV and EMAIL_ENABLED reported", err)
	}
}

func TestLoadConfigStorage(t *testing.T) {
	cfg, err := platform.LoadConfig(lookupFrom(requiredEnv(nil)))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Storage != nil {
		t.Errorf("storage without S3_ENDPOINT = %+v, want nil", cfg.Storage)
	}

	cfg, err = platform.LoadConfig(lookupFrom(requiredEnv(map[string]string{
		"S3_ENDPOINT": "http://minio:9000", "S3_PUBLIC_ENDPOINT": "https://files.example.id",
		"S3_BUCKET": "hris", "S3_ACCESS_KEY_ID": "k", "S3_SECRET_ACCESS_KEY": "s",
	})))
	if err != nil {
		t.Fatal(err)
	}
	st := cfg.Storage
	if st == nil || st.Endpoint.Host != "minio:9000" || st.PublicEndpoint.Host != "files.example.id" ||
		st.Region != platform.DefaultStorageRegion || st.Bucket != "hris" || st.AccessKeyID != "k" || st.SecretKey != "s" {
		t.Errorf("storage = %+v", st)
	}

	_, err = platform.LoadConfig(lookupFrom(requiredEnv(map[string]string{"S3_ENDPOINT": "minio:9000"})))
	for _, want := range []string{"S3_ENDPOINT", "S3_BUCKET", "S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want %s reported", err, want)
		}
	}
}

// TestLoadConfigFaceMatch: the fake face matching provider never starts in
// production, also when APP_ENV is left unset.
func TestLoadConfigFaceMatch(t *testing.T) {
	cfg, err := platform.LoadConfig(lookupFrom(requiredEnv(map[string]string{"APP_ENV": "development", "FACEMATCH_PROVIDER": "fake"})))
	if err != nil || cfg.FaceMatchProvider != "fake" {
		t.Fatalf("development fake = %q, %v", cfg.FaceMatchProvider, err)
	}
	cfg, err = platform.LoadConfig(lookupFrom(requiredEnv(nil)))
	if err != nil || cfg.FaceMatchProvider != "" {
		t.Fatalf("default = %q, %v; want empty (off)", cfg.FaceMatchProvider, err)
	}
	for _, env := range []map[string]string{
		{"APP_ENV": "production", "FACEMATCH_PROVIDER": "fake"},
		{"FACEMATCH_PROVIDER": "fake"},
		{"APP_ENV": "development", "FACEMATCH_PROVIDER": "acme"},
	} {
		if _, err := platform.LoadConfig(lookupFrom(requiredEnv(env))); err == nil || !strings.Contains(err.Error(), "FACEMATCH_PROVIDER") {
			t.Errorf("%v: error = %v, want FACEMATCH_PROVIDER refused", env, err)
		}
	}
}
