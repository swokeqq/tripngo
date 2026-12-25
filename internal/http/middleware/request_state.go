package middleware

import (
	"context"
	"time"
)

type requestStateKey struct{}

type requestState struct {
	ctx   context.Context
	start time.Time
	route string
}
