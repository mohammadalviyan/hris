package platform

import (
	"io"
	"log/slog"
)

// NewLogger returns a JSON slog logger writing to w at the given level.
// Every record carries the service name so api and worker logs can be told
// apart once they are collected in one place.
func NewLogger(w io.Writer, level slog.Level, service string) *slog.Logger {
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return slog.New(h).With(slog.String("service", service))
}
