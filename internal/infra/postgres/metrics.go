package postgres

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// otelpgx sets static attributes on its histogram. Attach the SQLSTATE at
// Record time, when the result is known, without recording a second duration.
type dbErrorKey struct{}

type dbMeterProvider struct{ metric.MeterProvider }

func (p dbMeterProvider) Meter(name string, opts ...metric.MeterOption) metric.Meter {
	return dbMeter{p.MeterProvider.Meter(name, opts...)}
}

type dbMeter struct{ metric.Meter }

func (m dbMeter) Float64Histogram(name string, opts ...metric.Float64HistogramOption) (metric.Float64Histogram, error) {
	h, err := m.Meter.Float64Histogram(name, opts...)
	if err != nil || name != "db.client.operation.duration" {
		return h, err
	}
	return durationHistogram{h}, nil
}

type durationHistogram struct{ metric.Float64Histogram }

func (h durationHistogram) Record(ctx context.Context, value float64, opts ...metric.RecordOption) {
	if attr, ok := ctx.Value(dbErrorKey{}).(attribute.KeyValue); ok {
		opts = append(opts[:len(opts):len(opts)], metric.WithAttributes(attr))
	}
	h.Float64Histogram.Record(ctx, value, opts...)
}
