package broker

import (
	"log/slog"

	"github.com/ThreeDotsLabs/watermill"
)

// SlogAdapter bridges stdlib log/slog to Watermill's LoggerAdapter interface.
type SlogAdapter struct {
	logger *slog.Logger
}

var _ watermill.LoggerAdapter = (*SlogAdapter)(nil)

// NewSlogAdapter wraps logger as a Watermill LoggerAdapter.
func NewSlogAdapter(logger *slog.Logger) *SlogAdapter {
	return &SlogAdapter{logger: logger}
}

// Error logs an error message with optional Watermill fields.
func (a *SlogAdapter) Error(msg string, err error, fields watermill.LogFields) {
	attrs := toAttrs(fields)
	if err != nil {
		attrs = append(attrs, slog.String("error", err.Error()))
	}
	a.logger.Error(msg, attrs...)
}

// Info logs an informational message.
func (a *SlogAdapter) Info(msg string, fields watermill.LogFields) {
	a.logger.Info(msg, toAttrs(fields)...)
}

// Debug logs a debug message.
func (a *SlogAdapter) Debug(msg string, fields watermill.LogFields) {
	a.logger.Debug(msg, toAttrs(fields)...)
}

// Trace logs a trace-level message as debug.
func (a *SlogAdapter) Trace(msg string, fields watermill.LogFields) {
	a.logger.Debug(msg, toAttrs(fields)...)
}

// With returns a derived adapter with attached fields.
func (a *SlogAdapter) With(fields watermill.LogFields) watermill.LoggerAdapter {
	return &SlogAdapter{logger: a.logger.With(toAttrs(fields)...)}
}

func toAttrs(fields watermill.LogFields) []any {
	if len(fields) == 0 {
		return nil
	}
	attrs := make([]any, 0, len(fields))
	for k, v := range fields {
		attrs = append(attrs, slog.Any(k, v))
	}
	return attrs
}
