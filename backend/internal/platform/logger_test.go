package platform_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/mohammadalviyan/hris/backend/internal/platform"
)

func TestNewLogger(t *testing.T) {
	var buf bytes.Buffer
	log := platform.NewLogger(&buf, slog.LevelInfo, "api")

	log.Debug("hidden")
	log.Info("started", slog.Int("port", 8080))

	lines := bytes.Split(bytes.TrimSpace(buf.Bytes()), []byte("\n"))
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1 (debug must be filtered): %s", len(lines), buf.String())
	}

	var rec map[string]any
	if err := json.Unmarshal(lines[0], &rec); err != nil {
		t.Fatalf("log line is not JSON: %v: %s", err, lines[0])
	}
	want := map[string]any{"level": "INFO", "msg": "started", "service": "api", "port": float64(8080)}
	for k, v := range want {
		if rec[k] != v {
			t.Errorf("record[%q] = %v, want %v", k, rec[k], v)
		}
	}
}
