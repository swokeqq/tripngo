package postgres_test

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/swokeqq/tripngo.git/internal/infra/postgres"
)

func TestDurationWithoutSampledSpan(t *testing.T) {
	reader := metric.NewManualReader()
	mp := metric.NewMeterProvider(metric.WithReader(reader))
	tracer := postgres.NewTracer(noop.NewTracerProvider(), mp)
	ctx := t.Context()
	conflict := fmt.Errorf("insert: %w", &pgconn.PgError{Code: "23505"})
	for _, err := range []error{conflict, nil} {
		start := pgx.TraceQueryStartData{SQL: "INSERT INTO trips (id) VALUES ($1)"}
		queryCtx := tracer.TraceQueryStart(ctx, nil, start)
		tracer.TraceQueryEnd(queryCtx, nil, pgx.TraceQueryEndData{Err: err})
	}

	var data metricdata.ResourceMetrics
	if err := reader.Collect(ctx, &data); err != nil {
		t.Fatal(err)
	}
	counts := make(map[string]uint64)
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "db.client.operation.duration" {
				continue
			}
			for _, point := range m.Data.(metricdata.Histogram[float64]).DataPoints {
				table, _ := point.Attributes.Value("db.collection.name")
				op, _ := point.Attributes.Value("db.operation.name")
				if table.AsString() != "trips" || op.AsString() != "INSERT" {
					t.Errorf("missing query attributes: %v", point.Attributes)
				}
				code, _ := point.Attributes.Value("error.type")
				counts[code.AsString()] += point.Count
			}
		}
	}
	if len(counts) != 2 || counts["23505"] != 1 || counts[""] != 1 {
		t.Fatalf("want one conflict and one success, got %v", counts)
	}
}
