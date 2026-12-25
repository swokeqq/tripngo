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

	metricsMiddleware, err := middleware.Metrics(tel.MeterProvider)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			cfg.ShutdownTimeout,
		)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("initialize metrics middleware: %w", err),
			tel.Shutdown(cleanupCtx),
		)
	}

	tripMetrics, err := telemetry.NewTripMetrics(tel.MeterProvider)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			cfg.ShutdownTimeout,
		)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("initialize trip metrics: %w", err),
			tel.Shutdown(cleanupCtx),
		)
	}

	dbTracer := postgres.NewTracer(tel.TracerProvider, tel.MeterProvider)

	dbPool, err := postgres.NewPool(ctx, cfg.Database, dbTracer)
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(
			context.WithoutCancel(ctx),
			cfg.ShutdownTimeout,
		)
		defer cancel()

		return nil, errors.Join(
			fmt.Errorf("initializing postgresql pool: %w", err),
			tel.Shutdown(cleanupCtx),
		)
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
	c.dbPool.Close()
	c.logger.Info("postgresql pool closed successfully")

	telErr := c.telemetry.Shutdown(ctx)
	if telErr != nil {
		telErr = fmt.Errorf("telemetry shutdown: %w", telErr)
	}
	if httpErr != nil {
		httpErr = fmt.Errorf("http server shutdown failed: %w", httpErr)
	}

	return errors.Join(httpErr, telErr)
}
