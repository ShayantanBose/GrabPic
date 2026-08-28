package worker

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/hibiken/asynq"
)

// NewAsynqLogger adapts the app's *slog.Logger to the interface asynq's
// server expects, so asynq's internal logs land in the configured log file.
func NewAsynqLogger(l *slog.Logger) asynq.Logger {
	return &asynqLogger{logger: l}
}

type asynqLogger struct {
	logger *slog.Logger
}

func (l *asynqLogger) Debug(args ...interface{}) { l.log(l.logger.Debug, args...) }
func (l *asynqLogger) Info(args ...interface{})  { l.log(l.logger.Info, args...) }
func (l *asynqLogger) Warn(args ...interface{})  { l.log(l.logger.Warn, args...) }
func (l *asynqLogger) Error(args ...interface{}) { l.log(l.logger.Error, args...) }
func (l *asynqLogger) Fatal(args ...interface{}) {
	l.log(l.logger.Error, args...)
	os.Exit(1)
}

// log treats args[0] as the message and the remainder as alternating
// key/value pairs, matching asynq's logging convention.
func (l *asynqLogger) log(level func(string, ...any), args ...interface{}) {
	if len(args) == 0 {
		return
	}
	msg := fmt.Sprint(args[0])
	attrs := make([]any, 0, len(args)-1)
	for _, a := range args[1:] {
		attrs = append(attrs, a)
	}
	level(msg, attrs...)
}
