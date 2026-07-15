// Package logger constructs the process-wide structured logger.
// (Starter uses zerolog; this template uses stdlib log/slog — see README.)
package logger

import (
	"log/slog"
	"os"
	"strings"
)

// New returns a slog.Logger configured from LOG_LEVEL / APP_ENV.
func New(level, appName, version, env string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: lvl}
	var h slog.Handler
	if env == "development" {
		h = slog.NewTextHandler(os.Stdout, opts)
	} else {
		h = slog.NewJSONHandler(os.Stdout, opts)
	}
	return slog.New(h).With("app", appName, "version", version, "env", env)
}
