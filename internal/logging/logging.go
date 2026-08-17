package logging

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
)

const EnvLevel = "DCONTEXT_LOG_LEVEL"

type configKey struct{}

type Config struct {
	Level string
}

func Resolve(flagValue, envValue string) (Config, error) {
	level := strings.TrimSpace(flagValue)
	if level == "" {
		level = strings.TrimSpace(envValue)
	}
	if level == "" {
		level = "info"
	}
	if _, err := ParseLevel(level); err != nil {
		return Config{}, err
	}
	return Config{Level: strings.ToLower(level)}, nil
}

func ResolveEnv(flagValue string) (Config, error) {
	return Resolve(flagValue, os.Getenv(EnvLevel))
}

func ParseLevel(value string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("invalid log level %q (supported: debug, info, warn, error)", value)
	}
}

func New(w io.Writer, config Config) (*slog.Logger, error) {
	level, err := ParseLevel(config.Level)
	if err != nil {
		return nil, err
	}
	if w == nil {
		return nil, errors.New("logging writer is required")
	}
	return slog.New(slog.NewJSONHandler(&prettyWriter{w: w}, &slog.HandlerOptions{Level: level})), nil
}

func With(ctx context.Context, logger *slog.Logger) context.Context {
	return context.WithValue(ctx, configKey{}, logger)
}

func FromContext(ctx context.Context) *slog.Logger {
	if logger, ok := ctx.Value(configKey{}).(*slog.Logger); ok && logger != nil {
		return logger
	}
	return slog.New(slog.NewJSONHandler(io.Discard, nil))
}

func Event(logger *slog.Logger, level slog.Level, command, operation, environment, result string, durationMS int64, errorClass string) {
	attrs := []any{"command", command, "operation", operation, "result", result, "duration_ms", durationMS}
	if environment != "" {
		attrs = append(attrs, "environment", environment)
	}
	if errorClass != "" {
		attrs = append(attrs, "error_class", errorClass)
	}
	logger.Log(context.Background(), level, "command event", attrs...)
}
