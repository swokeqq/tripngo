package postgres

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/trace"
)

type tracerContextKey struct{}

type Tracer struct {
	*otelpgx.Tracer

	trips   *otelpgx.Tracer
	history *otelpgx.Tracer
}

var (
	_ pgx.QueryTracer       = (*Tracer)(nil)
	_ pgx.PrepareTracer     = (*Tracer)(nil)
	_ pgx.ConnectTracer     = (*Tracer)(nil)
	_ pgx.CopyFromTracer    = (*Tracer)(nil)
	_ pgx.BatchTracer       = (*Tracer)(nil)
	_ pgxpool.AcquireTracer = (*Tracer)(nil)
)

func NewTracer(tp trace.TracerProvider, mp metric.MeterProvider) *Tracer {
	newTracer := func(table string) *otelpgx.Tracer {
		opts := []otelpgx.Option{
			otelpgx.WithTracerProvider(tp),
			otelpgx.WithMeterProvider(dbMeterProvider{mp}),
			otelpgx.WithMetricOperationName(otelpgx.SQLOperationName),
		}

		if table != "" {
			attr := attribute.String("db.collection.name", table)

			opts = append(opts,
				otelpgx.WithMeterAttributes(attr),
				otelpgx.WithTracerAttributes(attr),
			)
		}

		return otelpgx.NewTracer(opts...)
	}

	return &Tracer{
		Tracer:  newTracer(""),
		trips:   newTracer("trips"),
		history: newTracer("trip_status_history"),
	}
}

func (t *Tracer) tracerForSQL(sql string) *otelpgx.Tracer {
	fields := strings.Fields(strings.ToLower(sql))

	for i, field := range fields {
		switch field {
		case "from", "into", "update":
			if (i + 1) >= len(fields) {
				continue
			}

			table := strings.SplitN(fields[i+1], "(", 2)[0]

			switch table {
			case "trips":
				return t.trips
			case "trip_status_history":
				return t.history
			}
		}
	}

	return t.Tracer
}

func (t *Tracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	tracer := t.tracerForSQL(data.SQL)

	ctx = context.WithValue(ctx, tracerContextKey{}, tracer)

	return tracer.TraceQueryStart(ctx, conn, data)
}

func (t *Tracer) tracerFromContext(ctx context.Context) *otelpgx.Tracer {
	tracer, ok := ctx.Value(tracerContextKey{}).(*otelpgx.Tracer)
	if !ok {
		return t.Tracer
	}

	return tracer
}

func (t *Tracer) TraceQueryEnd(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryEndData) {
	ctx = withErrorType(ctx, data.Err)
	t.tracerFromContext(ctx).TraceQueryEnd(ctx, conn, data)
}

func (t *Tracer) TracePrepareStart(ctx context.Context, conn *pgx.Conn, data pgx.TracePrepareStartData) context.Context {
	tracer := t.tracerForSQL(data.SQL)

	ctx = context.WithValue(ctx, tracerContextKey{}, tracer)

	return tracer.TracePrepareStart(ctx, conn, data)
}

func (t *Tracer) TracePrepareEnd(ctx context.Context, conn *pgx.Conn, data pgx.TracePrepareEndData) {
	ctx = withErrorType(ctx, data.Err)
	t.tracerFromContext(ctx).TracePrepareEnd(ctx, conn, data)
}

func withErrorType(ctx context.Context, err error) context.Context {
	if err == nil || errors.Is(err, pgx.ErrNoRows) {
		return ctx
	}

	errorType := fmt.Sprintf("%T", err)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		errorType = pgErr.Code
	}

	attr := attribute.String("error.type", errorType)
	trace.SpanFromContext(ctx).SetAttributes(attr)
	// Metrics are collected even when the parent span was not sampled.
	return context.WithValue(ctx, dbErrorKey{}, attr)
}
