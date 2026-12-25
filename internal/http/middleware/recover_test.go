package middleware_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	api "github.com/swokeqq/tripngo.git/internal/generated"
	"github.com/swokeqq/tripngo.git/internal/http/middleware"
)

func TestRecover_NoPanic(t *testing.T) {
	var logs bytes.Buffer
	handler := middleware.Recover(slog.New(slog.NewJSONHandler(&logs, nil)))(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, "created")
		}),
	)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/", nil))

	if rec.Code != http.StatusCreated || rec.Body.String() != "created" {
		t.Errorf("unexpected response: %d %q", rec.Code, rec.Body.String())
	}
	if logs.Len() != 0 {
		t.Errorf("unexpected recovery log: %s", logs.String())
	}
}

// Capture the span passed to slog before the JSON handler discards the context.
type spanRecorder struct {
	slog.Handler
	spans []trace.SpanContext
}

func (h *spanRecorder) Handle(ctx context.Context, r slog.Record) error {
	h.spans = append(h.spans, trace.SpanContextFromContext(ctx))
	return h.Handler.Handle(ctx, r)
}

func TestRecover_Panic(t *testing.T) {
	const route = "/api/v1/trips/{tripId}"
	const panicMessage = "private panic details"

	var logs bytes.Buffer
	recorder := &spanRecorder{Handler: slog.NewJSONHandler(&logs, nil)}
	logger := slog.New(recorder)
	spans := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	reader := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(reader))
	active, err := middleware.Metrics(mp)
	if err != nil {
		t.Fatal(err)
	}
	router := chi.NewRouter()
	router.Use(middleware.Recover(logger))
	router.Use(middleware.Tracing(tp, mp))
	router.Use(middleware.Logging(logger))
	router.Use(otelhttp.RouteMiddleware)

	var span trace.SpanContext
	router.With(active).Get(route, func(_ http.ResponseWriter, r *http.Request) {
		span = trace.SpanContextFromContext(r.Context())
		panic(panicMessage)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/trips/123", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Errorf("unexpected Content-Type: %q", got)
	}
	var problem api.Problem
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v", err)
	}
	if problem.Code != "internal_error" || problem.Status != http.StatusInternalServerError ||
		problem.Instance == nil || *problem.Instance != req.URL.Path {
		t.Errorf("unexpected problem: %+v", problem)
	}
	if strings.Contains(rec.Body.String(), panicMessage) {
		t.Error("response exposed panic details")
	}
	if !span.IsValid() {
		t.Fatal("missing HTTP span in handler")
	}
	for i, logged := range recorder.spans {
		if !logged.Equal(span) {
			t.Errorf("log %d lost the HTTP span", i)
		}
	}
	checkPanicLogs(t, &logs, route, panicMessage)
	ended := spans.Ended()
	if len(ended) != 1 || ended[0].Status().Code != codes.Error || ended[0].Name() != "GET "+route {
		t.Fatalf("want one failed span for GET %s, got %v", route, ended)
	}
	checkPanicMetrics(t, reader, route)
}

func checkPanicMetrics(t *testing.T, reader *metric.ManualReader, route string) {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	var requests uint64
	var active []int64
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			switch m.Name {
			case "http.server.request.duration":
				for _, p := range m.Data.(metricdata.Histogram[float64]).DataPoints {
					path, _ := p.Attributes.Value("http.route")
					status, _ := p.Attributes.Value("http.response.status_code")
					if path.AsString() != route || status.AsInt64() != http.StatusInternalServerError {
						t.Errorf("unexpected HTTP attributes: %v", p.Attributes)
					}
					requests += p.Count
				}
			case "http.server.active_requests":
				for _, p := range m.Data.(metricdata.Sum[int64]).DataPoints {
					active = append(active, p.Value)
				}
			}
		}
	}
	if requests != 1 || len(active) != 1 || active[0] != 0 {
		t.Errorf("want one completed request and zero active, got %d and %v", requests, active)
	}
}

func checkPanicLogs(t *testing.T, logs io.Reader, route, panicMessage string) {
	t.Helper()
	var records [2]struct {
		Msg, Level, Stack, Panic, Method, Route string
		Status                                  int
		Duration                                *int64 `json:"duration_ms"`
	}
	dec := json.NewDecoder(logs)
	for i := range records {
		if err := dec.Decode(&records[i]); err != nil {
			t.Fatalf("decode log %d: %v", i, err)
		}
		r := records[i]
		if r.Level != "ERROR" {
			t.Errorf("log %d: level = %s, want ERROR", i, r.Level)
		}
	}
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		t.Error("expected exactly two log records")
	}
	if r := records[0]; r.Msg != "panic recovered" || r.Stack == "" || r.Panic != panicMessage {
		t.Errorf("unexpected panic log: %+v", r)
	}
	r := records[1]
	if r.Msg != "request handled" || r.Method != http.MethodGet || r.Route != route ||
		r.Status != http.StatusInternalServerError || r.Duration == nil || *r.Duration < 0 {
		t.Errorf("unexpected request log: %+v", r)
	}
}

func TestRecover_ResponseStarted(t *testing.T) {
	rec := httptest.NewRecorder()
	handler := middleware.Recover(slog.New(slog.DiscardHandler))(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "partial")
			panic("failure after write")
		}),
	)

	expectAbort(t, handler, rec)
	if rec.Code != http.StatusOK || rec.Body.String() != "partial" {
		t.Errorf("recovery modified a started response: %d %q", rec.Code, rec.Body.String())
	}
}

func TestRecover_AbortHandler(t *testing.T) {
	var logs bytes.Buffer
	rec := httptest.NewRecorder()
	handler := middleware.Recover(slog.New(slog.NewJSONHandler(&logs, nil)))(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic(http.ErrAbortHandler)
		}),
	)

	expectAbort(t, handler, rec)
	if logs.Len() != 0 || rec.Body.Len() != 0 {
		t.Errorf("unexpected log or body on abort: %q, %q", logs.String(), rec.Body.String())
	}
}

func expectAbort(t *testing.T, handler http.Handler, rec *httptest.ResponseRecorder) {
	t.Helper()
	defer func() {
		if v := recover(); v != http.ErrAbortHandler {
			t.Fatalf("panic = %v, want http.ErrAbortHandler", v)
		}
	}()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
}
