package telemetry

import (
	"context"
	"errors"
	"fmt"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

type Telemetry struct {
	MeterProvider  *sdkmetric.MeterProvider
	TracerProvider *sdktrace.TracerProvider
}

func New(ctx context.Context, version string, timeout time.Duration) (*Telemetry, error) {
	res, err := newResource(ctx, version)
	if err != nil {
		return nil, err
	}

	tp, err := newTracerProvider(ctx, res)
	if err != nil {
		return nil, err
	}

	mp, err := newMeterProvider(ctx, res)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			timeout,
		)
		defer cancel()

		shutdownErr := tp.Shutdown(cleanupCtx)

		return nil, errors.Join(
			fmt.Errorf("create meter provider: %w", err), shutdownErr,
		)
	}
	return &Telemetry{MeterProvider: mp, TracerProvider: tp}, nil
}

func (t *Telemetry) Shutdown(ctx context.Context) error {
	metricErr := t.MeterProvider.Shutdown(ctx)
	traceErr := t.TracerProvider.Shutdown(ctx)

	return errors.Join(metricErr, traceErr)
}
