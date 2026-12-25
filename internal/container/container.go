package container

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/swokeqq/tripngo.git/internal/config"
	api "github.com/swokeqq/tripngo.git/internal/generated"
	"github.com/swokeqq/tripngo.git/internal/http/middleware"
	"github.com/swokeqq/tripngo.git/internal/http/ready"
	"github.com/swokeqq/tripngo.git/internal/http/server"
	createh "github.com/swokeqq/tripngo.git/internal/http/trip/create"
	finishh "github.com/swokeqq/tripngo.git/internal/http/trip/finish"
	geth "github.com/swokeqq/tripngo.git/internal/http/trip/get"
	"github.com/swokeqq/tripngo.git/internal/infra/postgres"
	"github.com/swokeqq/tripngo.git/internal/infra/postgres/transaction"
	"github.com/swokeqq/tripngo.git/internal/infra/telemetry"
	triprepo "github.com/swokeqq/tripngo.git/internal/repository/trip"
	createuc "github.com/swokeqq/tripngo.git/internal/usecase/trip/create"
	finishuc "github.com/swokeqq/tripngo.git/internal/usecase/trip/finish"
	getuc "github.com/swokeqq/tripngo.git/internal/usecase/trip/get"
)

const telemetryShutdownTimeout = 2 * time.Second

type Container struct {
	httpServer *http.Server
	dbPool     *pgxpool.Pool
	logger     *slog.Logger
	telemetry  *telemetry.Telemetry
}

func New(ctx context.Context, cfg *config.Config, logger *slog.Logger) (*Container, error) {
	tel, err := telemetry.New(ctx, "dev", cfg.ShutdownTimeout)
	if err != nil {
		return nil, fmt.Errorf("initialize telemetry: %w", err)
	}

	cleanup := func(cause error) error {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			min(cfg.ShutdownTimeout, telemetryShutdownTimeout),
		)
		defer cancel()
		return errors.Join(cause, tel.Shutdown(cleanupCtx))
	}

	metricsMiddleware, err := middleware.Metrics(tel.MeterProvider)
	if err != nil {
		return nil, cleanup(fmt.Errorf("initialize metrics middleware: %w", err))
	}

	tripMetrics, err := telemetry.NewTripMetrics(tel.MeterProvider)
	if err != nil {
		return nil, cleanup(fmt.Errorf("initialize trip metrics: %w", err))
	}

	dbTracer := postgres.NewTracer(tel.TracerProvider, tel.MeterProvider)

	dbPool, err := postgres.NewPool(ctx, cfg.Database, dbTracer)
	if err != nil {
		return nil, cleanup(fmt.Errorf("initializing postgresql pool: %w", err))
	}

	txManager := transaction.NewTxManager(dbPool)
	trips := triprepo.NewRepository(txManager, cfg.Database.QueryTimeout)
	history := triprepo.NewHistoryRepository(txManager, cfg.Database.QueryTimeout)

	now := func() time.Time { return time.Now().UTC() }

	createUC := createuc.New(trips, history, txManager, tripMetrics, now, uuid.NewString)
	getUC := getuc.New(trips)
	finishUC := finishuc.New(trips, history, txManager, tripMetrics, now)

	createHandler := createh.New(createUC, logger)
	getHandler := geth.New(getUC, logger)
	finishHandler := finishh.New(finishUC, logger)
	readyHandler := ready.New(dbPool, cfg.Database.QueryTimeout)

	apiSrv := server.New(createHandler, getHandler, finishHandler, readyHandler, logger)

	r := chi.NewRouter()

	r.Use(middleware.Recover(logger))
	r.Use(middleware.Tracing(tel.TracerProvider, tel.MeterProvider))
	r.Use(middleware.Logging(logger))
	r.Use(otelhttp.RouteMiddleware)

	api.HandlerWithOptions(apiSrv, api.ChiServerOptions{
		BaseRouter:       r.With(metricsMiddleware),
		ErrorHandlerFunc: apiSrv.ParamErrorHandler,
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadTimeout:       cfg.HTTPReadTimeout,
		ReadHeaderTimeout: cfg.HTTPReadHeaderTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
	}

	return &Container{
		httpServer: srv,
		dbPool:     dbPool,
		logger:     logger,
		telemetry:  tel,
	}, nil
}

func (c *Container) Run() error {
	c.logger.Info("starting HTTP server", slog.String("addr", c.httpServer.Addr))
	if err := c.httpServer.ListenAndServe(); err != nil &&
		!errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("listen and serve: %w", err)
	}
	return nil
}

func (c *Container) Stop(ctx context.Context) error {
	c.logger.Info("stopping HTTP server...")

	httpErr := c.httpServer.Shutdown(ctx)

	// pgxpool.Close waits for borrowed connections even after HTTP shutdown
	// times out. Don't let a stuck request extend the process deadline.
	poolClosed := make(chan struct{})
	go func() {
		c.dbPool.Close()
		close(poolClosed)
	}()
	var poolErr error
	select {
	case <-poolClosed:
		c.logger.Info("postgresql pool closed successfully")
	case <-ctx.Done():
		poolErr = fmt.Errorf("postgresql pool shutdown: %w", ctx.Err())
	}

	telCtx, cancel := context.WithTimeout(ctx, telemetryShutdownTimeout)
	defer cancel()

	if err := c.telemetry.Shutdown(telCtx); err != nil {
		c.logger.Warn(
			"telemetry shutdown failed",
			slog.Any("error", err),
		)
	}

	if httpErr != nil {
		httpErr = fmt.Errorf("http server shutdown failed: %w", httpErr)
	}

	return errors.Join(httpErr, poolErr)
}
