package middleware

import (
	"log/slog"
	"time"
)

type requestStateKey struct{}

type requestState struct {
	logger *slog.Logger
	start  time.Time
}
