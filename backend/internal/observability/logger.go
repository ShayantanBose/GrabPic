package observability

import (
	"bufio"
	"fmt"
	"log/slog"
	"os"

	"github.com/ShayantanBose/GrabPic/internal/config"
)

func NewLogger(cfg *config.Config) (*slog.Logger, func() error, error) {
	level := parseLevel(cfg.LogLevel)
	opts := &slog.HandlerOptions{Level: level}

	if level == slog.LevelDebug {
		handler := slog.NewTextHandler(os.Stderr, opts)
		return slog.New(handler), func() error { return nil }, nil
	}

	if cfg.LogFile == "stdout" || cfg.LogFile == "-" {
		handler := slog.NewJSONHandler(os.Stdout, opts)
		return slog.New(handler), func() error { return nil }, nil
	}

	f, err := os.OpenFile(cfg.LogFile, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return nil, nil, fmt.Errorf("open log file: %w", err)
	}

	buf := bufio.NewWriterSize(f, 8192)
	handler := slog.NewJSONHandler(buf, opts)

	cleanup := func() error {
		if err := buf.Flush(); err != nil {
			return fmt.Errorf("flush log buffer: %w", err)
		}
		return f.Close()
	}

	return slog.New(handler), cleanup, nil
}

func parseLevel(s string) slog.Level {
	var level slog.Level
	if err := level.UnmarshalText([]byte(s)); err != nil {
		return slog.LevelInfo
	}
	return level
}
