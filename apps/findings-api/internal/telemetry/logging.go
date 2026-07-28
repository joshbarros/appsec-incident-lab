// Package telemetry contains the structured logger and OpenTelemetry setup.
package telemetry

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
)

// NewLogger returns a slog.Logger that writes JSON to stdout.
// The service field is always added so log shippers can route on it.
func NewLogger(service, env, level string) *slog.Logger {
	return newLoggerWithWriter(service, env, level, os.Stdout)
}

func newLoggerWithWriter(service, env, level string, w io.Writer) *slog.Logger {
	lvl := parseLevel(level)
	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level:     lvl,
		AddSource: false,
	})
	base := slog.New(handler).With(
		slog.String("service", service),
		slog.String("env", env),
	)
	return base
}

func parseLevel(s string) slog.Level {
	switch strings.ToLower(s) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// CtxWithLogger stores a logger inside the context.
func CtxWithLogger(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

// LoggerFromCtx returns the logger from context, falling back to default.
func LoggerFromCtx(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(ctxKey{}).(*slog.Logger); ok && l != nil {
		return l
	}
	return slog.Default()
}

type ctxKey struct{}
