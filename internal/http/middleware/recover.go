package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"

	"github.com/swokeqq/tripngo.git/internal/http/response"
)

func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			state := &requestState{
				ctx:   r.Context(),
				start: time.Now(),
			}

			ctx := context.WithValue(r.Context(), requestStateKey{}, state)
			r = r.WithContext(ctx)

			ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
			defer func() {
				if v := recover(); v != nil {
					if v == http.ErrAbortHandler {
						panic(v)
					}
					logger.ErrorContext(
						state.ctx,
						"panic recovered",
						slog.Any("panic", v),
						slog.String("stack", string(debug.Stack())),
					)

					if ww.Status() != 0 {
						panic(http.ErrAbortHandler)
					}
					response.WriteProblem(
						ww,
						r,
						errors.New("internal server error"),
					)
					logger.LogAttrs(
						state.ctx,
						slog.LevelError,
						"request handled",
						slog.String("method", r.Method),
						slog.String("route", state.route),
						slog.Int("status", http.StatusInternalServerError),
						slog.Int64("duration_ms", time.Since(state.start).Milliseconds()),
					)
				}
			}()

			next.ServeHTTP(ww, r)
		})
	}
}
