package platform_test

import (
	"log/slog"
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

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		want    platform.Config
		wantErr []string
	}{
		{
			name: "defaults",
			env:  map[string]string{"DATABASE_URL": "postgres://app@db/hris"},
			want: platform.Config{
				HTTPAddr:    ":8080",
				DatabaseURL: "postgres://app@db/hris",
				LogLevel:    slog.LevelInfo,
			},
		},
		{
			name: "overrides",
			env: map[string]string{
				"DATABASE_URL": "postgres://app@db/hris",
				"HTTP_ADDR":    "127.0.0.1:9090",
				"LOG_LEVEL":    "DEBUG",
			},
			want: platform.Config{
				HTTPAddr:    "127.0.0.1:9090",
				DatabaseURL: "postgres://app@db/hris",
				LogLevel:    slog.LevelDebug,
			},
		},
		{
			name: "blank values fall back to defaults",
			env: map[string]string{
				"DATABASE_URL": "postgres://app@db/hris",
				"HTTP_ADDR":    "  ",
				"LOG_LEVEL":    "",
			},
			want: platform.Config{
				HTTPAddr:    ":8080",
				DatabaseURL: "postgres://app@db/hris",
				LogLevel:    slog.LevelInfo,
			},
		},
		{
			name:    "missing database url",
			env:     map[string]string{},
			wantErr: []string{"DATABASE_URL is required"},
		},
		{
			name:    "reports every problem at once",
			env:     map[string]string{"LOG_LEVEL": "verbose"},
			wantErr: []string{"DATABASE_URL is required", `LOG_LEVEL: unknown level "verbose"`},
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
			if got != tc.want {
				t.Errorf("LoadConfig() = %+v, want %+v", got, tc.want)
			}
		})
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
