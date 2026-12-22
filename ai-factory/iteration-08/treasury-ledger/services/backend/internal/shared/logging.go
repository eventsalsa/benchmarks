package shared

import (
	"context"
	"log/slog"
)

// StoreLogger adapts slog.Logger to the minimal eventsalsa store.Logger interface.
type StoreLogger struct {
	logger *slog.Logger
}

// NewStoreLogger constructs a StoreLogger, defaulting to slog.Default when nil.
func NewStoreLogger(logger *slog.Logger) StoreLogger {
	if logger == nil {
		logger = slog.Default()
	}
	return StoreLogger{logger: logger}
}

// Debug logs debug-level operational details.
func (l StoreLogger) Debug(ctx context.Context, msg string, keyvals ...any) {
	l.logger.DebugContext(ctx, msg, keyvals...)
}

// Info logs informational operational messages.
func (l StoreLogger) Info(ctx context.Context, msg string, keyvals ...any) {
	l.logger.InfoContext(ctx, msg, keyvals...)
}

// Error logs failure messages.
func (l StoreLogger) Error(ctx context.Context, msg string, keyvals ...any) {
	l.logger.ErrorContext(ctx, msg, keyvals...)
}
