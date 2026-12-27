// Package msgkit provides Watermill outbox, canonical envelope, DLQ, and NATS helpers.
package msgkit

import (
	"log/slog"

	"github.com/ThreeDotsLabs/watermill"
)

// WatermillSlogLogger adapts stdlib log/slog to watermill.LoggerAdapter.
type WatermillSlogLogger struct {
	logger *slog.Logger
	fields watermill.LogFields
}

// NewWatermillSlogLogger wraps logger for Watermill components.
func NewWatermillSlogLogger(logger *slog.Logger) watermill.LoggerAdapter {
	if logger == nil {
		logger = slog.Default()
	}
	return &WatermillSlogLogger{logger: logger}
}

func (l *WatermillSlogLogger) args(fields watermill.LogFields) []any {
	merged := make([]any, 0, (len(l.fields)+len(fields))*2)
	for k, v := range l.fields {
		merged = append(merged, k, v)
	}
	for k, v := range fields {
		merged = append(merged, k, v)
	}
	return merged
}

func (l *WatermillSlogLogger) Error(msg string, err error, fields watermill.LogFields) {
	a := append(l.args(fields), "error", err)
	l.logger.Error(msg, a...)
}

func (l *WatermillSlogLogger) Info(msg string, fields watermill.LogFields) {
	l.logger.Info(msg, l.args(fields)...)
}

func (l *WatermillSlogLogger) Debug(msg string, fields watermill.LogFields) {
	l.logger.Debug(msg, l.args(fields)...)
}

func (l *WatermillSlogLogger) Trace(msg string, fields watermill.LogFields) {
	l.logger.Debug(msg, l.args(fields)...)
}

func (l *WatermillSlogLogger) With(fields watermill.LogFields) watermill.LoggerAdapter {
	cp := make(watermill.LogFields, len(l.fields)+len(fields))
	for k, v := range l.fields {
		cp[k] = v
	}
	for k, v := range fields {
		cp[k] = v
	}
	return &WatermillSlogLogger{logger: l.logger, fields: cp}
}
