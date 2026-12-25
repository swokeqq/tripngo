package middleware

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

func Logging(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()

			ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
			if state, ok := r.Context().Value(requestStateKey{}).(*requestState); ok {
				// Finalize a handler panic before otelhttp ends the span and records
				// HTTP metrics. The outer Recover still protects the middleware itself.
				defer state.recoverRequest(ww, r)
			}

			next.ServeHTTP(ww, r)

			status := ww.Status()

			if status == 0 {
				status = http.StatusOK
			}

			if status >= http.StatusInternalServerError {
				trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("error.type", strconv.Itoa(status)))
			}
			logRequest(logger, r, status, start)
		})
	}
}

func logRequest(logger *slog.Logger, r *http.Request, status int, start time.Time) {
	level := slog.LevelInfo
	if status >= http.StatusInternalServerError {
		level = slog.LevelError
	}
	logger.LogAttrs(r.Context(), level, "request handled",
		slog.String("method", r.Method),
		slog.String("route", r.Pattern),
		slog.Int("status", status),
		slog.Int64("duration_ms", time.Since(start).Milliseconds()),
	)
}
