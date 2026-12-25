package middleware

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"github.com/swokeqq/tripngo.git/internal/http/response"
)

func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			state := &requestState{logger: logger, start: time.Now()}
			r = r.WithContext(context.WithValue(r.Context(), requestStateKey{}, state))
			ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
			defer state.recoverRequest(ww, r)
			next.ServeHTTP(ww, r)
		})
	}
}

func (s *requestState) recoverRequest(w chimiddleware.WrapResponseWriter, r *http.Request) {
	v := recover()
	if v == nil {
		return
	}
	if v == http.ErrAbortHandler {
		panic(v)
	}

	span := trace.SpanFromContext(r.Context())
	span.SetStatus(codes.Error, "panic")
	span.SetAttributes(attribute.String("error.type", "panic"))
	s.logger.ErrorContext(r.Context(), "panic recovered",
		slog.Any("panic", v), slog.String("stack", string(debug.Stack())))

	if w.Status() != 0 {
		logRequest(s.logger, r, w.Status(), s.start)
		panic(http.ErrAbortHandler)
	}
	response.WriteProblem(w, r, errors.New("internal server error"))
	logRequest(s.logger, r, http.StatusInternalServerError, s.start)
}
