//go:build integration

package trip_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/swokeqq/tripngo.git/internal/config"
	domaintrip "github.com/swokeqq/tripngo.git/internal/domain/trip"
	"github.com/swokeqq/tripngo.git/internal/infra/postgres"
	"github.com/swokeqq/tripngo.git/internal/infra/postgres/transaction"
	"github.com/swokeqq/tripngo.git/internal/model"
	triprepo "github.com/swokeqq/tripngo.git/internal/repository/trip"
)

var (
	startPoint = domaintrip.Coordinates{Latitude: 20, Longitude: 30}
	endPoint   = domaintrip.Coordinates{Latitude: 19, Longitude: 31}
	price      = 1201
	ctxTimeout = 3 * time.Second
)

func setupTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	pool, err := postgres.NewPool(t.Context(), cfg.Database, nil)
	if err != nil {
		t.Fatalf("create database pool: %v", err)
	}

	t.Cleanup(pool.Close)

	return pool
}

func TestRepository_SaveAndGet(t *testing.T) {
	pool := setupTestDB(t)
	ctx := t.Context()

	txManager := transaction.NewTxManager(pool)
	repo := triprepo.NewRepository(txManager, ctxTimeout)

	tripID := uuid.NewString()
	userID := uuid.NewString()
	driverID := uuid.NewString()

	createdAt := time.Now().UTC().Truncate(time.Microsecond)

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), ctxTimeout)
		defer cancel()

		_, err := pool.Exec(cleanupCtx,
			"DELETE FROM trips WHERE id= $1", tripID)
		if err != nil {
			t.Errorf("cleanup trip: %v", err)
		}
	})

	tr, err := domaintrip.New(tripID, userID, driverID, startPoint, endPoint, int64(price), createdAt)
	if err != nil {
		t.Fatalf("create domain trip: %v", err)
	}

	if err := repo.Save(ctx, tr); err != nil {
		t.Fatalf("save trip: %v", err)
	}

	got, err := repo.GetByID(ctx, tripID)
	if err != nil {
		t.Fatalf("get trip: %v", err)
	}

	if got == nil {
		t.Fatalf("expected trip, got nil")
	}

	if got.ID != tripID {
		t.Errorf("got trip_id = %s, want %s", got.ID, tripID)
	}

	if got.UserID != userID {
		t.Errorf("got user_id = %s, want %s", got.UserID, userID)
	}

	if got.DriverID != driverID {
		t.Errorf("got driver_id = %s, want %s", got.DriverID, driverID)
	}

	if got.StartPoint != startPoint {
		t.Errorf("start_point = %+v, want %+v", got.StartPoint, startPoint)
	}

	if got.EndPoint != endPoint {
		t.Errorf("end_point = %+v, want %+v", got.EndPoint, endPoint)
	}

	if got.Price != int64(price) {
		t.Errorf("got price = %d, want %d", got.Price, price)
	}

	if !got.CreatedAt.Equal(createdAt) {
		t.Errorf("got created_at = %q, want %q", got.CreatedAt, createdAt)
	}

	if !got.StartedAt.Equal(createdAt) {
		t.Errorf("got started_at = %q, want %q", got.StartedAt, createdAt)
	}
	if got.UpdatedAt == nil || !got.UpdatedAt.Equal(createdAt) {
		t.Errorf("got updated_at = %v, want %v", got.UpdatedAt, createdAt)
	}

	if got.Status != domaintrip.StatusActive {
		t.Errorf("got status = %s, want %s", got.Status, domaintrip.StatusActive)
	}

	if got.FinishedAt != nil {
		t.Errorf("got finished_at = %q, want nil", got.FinishedAt)
	}
}

func TestRepository_DriverBusy(t *testing.T) {
	pool := setupTestDB(t)
	txManager := transaction.NewTxManager(pool)
	ctx := t.Context()
	repo := triprepo.NewRepository(txManager, ctxTimeout)

	driverID := uuid.NewString()
	firstTripID := uuid.NewString()
	secondTripID := uuid.NewString()
	userID := uuid.NewString()
	createdAt := time.Now().UTC().Truncate(time.Microsecond)

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), ctxTimeout)
		defer cancel()
		_, err := pool.Exec(cleanupCtx, "DELETE FROM trips WHERE id IN ($1, $2)", firstTripID, secondTripID)
		if err != nil {
			t.Errorf("cleanup table: %v", err)
		}
	})

	firstTrip, err := domaintrip.New(firstTripID, userID, driverID, startPoint, endPoint, int64(price), createdAt)
	if err != nil {
		t.Fatalf("create first trip: %v", err)
	}
	secondTrip, err := domaintrip.New(secondTripID, userID, driverID, startPoint, endPoint, int64(price), createdAt)
	if err != nil {
		t.Fatalf("create second trip: %v", err)
	}

	if err := repo.Save(ctx, firstTrip); err != nil {
		t.Fatalf("save first trip: %v", err)
	}
	err = repo.Save(ctx, secondTrip)
	if !errors.Is(err, domaintrip.ErrDriverBusy) {
		t.Fatalf("save second trip: got %v, want ErrDriverBusy", err)
	}
}

func TestRepository_Finish(t *testing.T) {
	pool := setupTestDB(t)
	txManager := transaction.NewTxManager(pool)
	ctx := t.Context()
	repo := triprepo.NewRepository(txManager, ctxTimeout)

	tripID := uuid.NewString()
	userID := uuid.NewString()
	driverID := uuid.NewString()

	createdAt := time.Now().UTC().Truncate(time.Microsecond)
	finishedAt := createdAt.Add(time.Hour)

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), ctxTimeout)
		defer cancel()

		_, err := pool.Exec(cleanupCtx,
			"DELETE FROM trips WHERE id = $1", tripID)
		if err != nil {
			t.Errorf("cleanup trip: %v", err)
		}
	})

	tr, err := domaintrip.New(tripID, userID, driverID, startPoint, endPoint, int64(price), createdAt)
	if err != nil {
		t.Fatalf("create trip: %v", err)
	}

	if err := repo.Save(ctx, tr); err != nil {
		t.Fatalf("save trip: %v", err)
	}

	if err := tr.Finish(finishedAt); err != nil {
		t.Fatalf("finish domain trip: %v", err)
	}

	if err := repo.Finish(ctx, tr); err != nil {
		t.Fatalf("finish repo trip: %v", err)
	}

	got, err := repo.GetByID(ctx, tripID)
	if err != nil {
		t.Fatalf("get trip: %v", err)
	}
	if got == nil {
		t.Fatalf("expected trip, got nil")
	}

	if got.Status != domaintrip.StatusCompleted {
		t.Errorf("status = %s, want %s", got.Status, domaintrip.StatusCompleted)
	}

	if got.FinishedAt == nil || !got.FinishedAt.Equal(finishedAt) {
		t.Errorf("finished_at = %v, want %v", got.FinishedAt, finishedAt)
	}

	if got.UpdatedAt == nil || !got.UpdatedAt.Equal(finishedAt) {
		t.Errorf("updated_at = %v, want %v", got.UpdatedAt, finishedAt)
	}

	if !got.CreatedAt.Equal(createdAt) {
		t.Errorf("created_at = %v, want %v", got.CreatedAt, createdAt)
	}

	if err = repo.Finish(ctx, tr); !errors.Is(err, domaintrip.ErrTripCompleted) {
		t.Errorf("second finish: got %v, want ErrTripCompleted", err)
	}
}

func TestTransaction_Rollback(t *testing.T) {
	pool := setupTestDB(t)
	txManager := transaction.NewTxManager(pool)
	ctx := t.Context()

	repo := triprepo.NewRepository(txManager, ctxTimeout)
	history := triprepo.NewHistoryRepository(txManager, ctxTimeout)

	tripID := uuid.NewString()
	userID := uuid.NewString()
	driverID := uuid.NewString()

	createdAt := time.Now().UTC().Truncate(time.Microsecond)

	tr, err := domaintrip.New(tripID, userID, driverID, startPoint, endPoint, int64(price), createdAt)
	if err != nil {
		t.Fatalf("create trip: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), ctxTimeout)
		defer cancel()
		_, err := pool.Exec(cleanupCtx, "DELETE FROM trips WHERE id = $1", tripID)
		if err != nil {
			t.Errorf("cleanup trips: %v", err)
		}
	})

	record := &model.TripStatusHistory{
		TripID:     tripID,
		FromStatus: nil,
		ToStatus:   string(domaintrip.StatusActive),
		ChangedAt:  createdAt,
	}

	errForcedRollback := errors.New("forced rollback")

	err = txManager.Do(ctx, func(txCtx context.Context) error {
		if err := repo.Save(txCtx, tr); err != nil {
			return err
		}
		if err := history.Add(txCtx, record); err != nil {
			return err
		}

		return errForcedRollback
	})

	if err != errForcedRollback {
		t.Errorf("expected forced rollback err, got %v", err)
	}
	gotTrip, err := repo.GetByID(ctx, tripID)
	if !errors.Is(err, domaintrip.ErrTripNotFound) {
		t.Errorf("get trip: got %v, want %v", err, domaintrip.ErrTripNotFound)
	}
	if gotTrip != nil {
		t.Errorf("get trip: expected nil got %+v", gotTrip)
	}

	gotHistory, err := history.GetByTripID(ctx, tripID)
	if err != nil {
		t.Fatalf("get trip history: %v", err)
	}

	if len(gotHistory) != 0 {
		t.Errorf("expected empty history, got %+v", gotHistory)
	}
}
