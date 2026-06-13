package logger

import (
	"context"
	"log/slog"
	"os"
	"strings"
	"sync"
)

type contextKey int

const requestIDKey contextKey = iota

var (
	global *slog.Logger
	once   sync.Once
)

// Init configures the global logger. Must be called before the first log statement.
// Subsequent calls are no-ops (sync.Once).
func Init(level, format string) {
	once.Do(func() {
		opts := &slog.HandlerOptions{Level: parseLevel(level)}
		var h slog.Handler
		if strings.ToLower(format) == "json" {
			h = slog.NewJSONHandler(os.Stdout, opts)
		} else {
			h = slog.NewTextHandler(os.Stdout, opts)
		}
		global = slog.New(h)
	})
}

// get returns the global logger, initialising with safe defaults if Init was never called.
// Uses the same once, so Init and get are mutually exclusive for the initialisation path.
func get() *slog.Logger {
	once.Do(func() {
		global = slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	})
	return global
}

func Info(ctx context.Context, msg string, args ...any) {
	get().InfoContext(ctx, msg, withRequestID(ctx, args)...)
}

func Error(ctx context.Context, msg string, args ...any) {
	get().ErrorContext(ctx, msg, withRequestID(ctx, args)...)
}

func Debug(ctx context.Context, msg string, args ...any) {
	get().DebugContext(ctx, msg, withRequestID(ctx, args)...)
}

func Warn(ctx context.Context, msg string, args ...any) {
	get().WarnContext(ctx, msg, withRequestID(ctx, args)...)
}

func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey, id)
}

func withRequestID(ctx context.Context, args []any) []any {
	if id, ok := ctx.Value(requestIDKey).(string); ok && id != "" {
		return append([]any{"request_id", id}, args...)
	}
	return args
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
