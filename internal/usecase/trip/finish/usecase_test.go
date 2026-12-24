package finish_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	domaintrip "github.com/swokeqq/tripngo.git/internal/domain/trip"
	"github.com/swokeqq/tripngo.git/internal/model"
	"github.com/swokeqq/tripngo.git/internal/usecase/trip/finish"
)

var (
	createTime       = time.Date(2026, 12, 5, 17, 0, 0, 0, time.UTC)
	finishTime       = time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC)
	secondFinishTime = finishTime.Add(time.Hour)

	startPoint   = domaintrip.Coordinates{Latitude: 20, Longitude: 30}
	endPoint     = domaintrip.Coordinates{Latitude: 19, Longitude: 31}
	tripID       = "trip_id"
	userID       = "user_id"
	driverID     = "driver_id"
	price        = 1000
	statusActive = string(domaintrip.StatusActive)
)

func TestFinish_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	trips := NewMocktripRepository(ctrl)
	history := NewMockhistoryRepository(ctrl)
	tx := NewMocktxManager(ctrl)

	metrics := NewMocktripMetrics(ctrl)

	ctx := context.Background()
	txCtx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)

	tx.EXPECT().Do(ctx, gomock.Any()).DoAndReturn(
		func(_ context.Context, run func(context.Context) error) error {
			return run(txCtx)
		},
	)

	tr, err := domaintrip.New(tripID, userID, driverID,
		startPoint, endPoint, int64(price), createTime)

	if err != nil || tr == nil {
		t.Fatalf("create trip: %v", err)
	}

	trips.EXPECT().GetByID(txCtx, tripID).Return(tr, nil)
	trips.EXPECT().Finish(txCtx, gomock.Any()).Return(nil)
	metrics.EXPECT().TripCompleted(ctx).Times(1)

	wantHistory := &model.TripStatusHistory{
		TripID:     tripID,
		FromStatus: &statusActive,
		ToStatus:   string(domaintrip.StatusCompleted),
		ChangedAt:  finishTime,
	}

	history.EXPECT().Add(txCtx, gomock.Eq(wantHistory)).Return(nil)

	uc := finish.New(
		trips,
		history,
		tx,
		metrics,
		func() time.Time { return finishTime },
	)

	got, err := uc.Finish(ctx, tripID)
	if err != nil || got == nil {
		t.Fatalf("finish trip error: %v", err)
	}
	if got.Status != domaintrip.StatusCompleted {
		t.Errorf("status = %v, want %v", got.Status, domaintrip.StatusCompleted)
	}
	if got.FinishedAt == nil || !got.FinishedAt.Equal(finishTime) {
		t.Errorf("finished = %q, want %q", got.FinishedAt, finishTime)
	}
}

func TestFinish_AlreadyComplete(t *testing.T) {
	ctrl := gomock.NewController(t)
	trips := NewMocktripRepository(ctrl)
	history := NewMockhistoryRepository(ctrl)
	tx := NewMocktxManager(ctrl)

	metrics := NewMocktripMetrics(ctrl)

	ctx := context.Background()
	txCtx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)

	tr, err := domaintrip.New(tripID, userID, driverID,
		startPoint, endPoint, int64(price), createTime)

	if err != nil || tr == nil {
		t.Fatalf("create trip: %v", err)
	}

	if err := tr.Finish(finishTime); err != nil {
		t.Fatalf("finish trip: %v", err)
	}

	tx.EXPECT().Do(ctx, gomock.Any()).DoAndReturn(
		func(_ context.Context, run func(context.Context) error) error {
			return run(txCtx)
		},
	)

	trips.EXPECT().GetByID(txCtx, tripID).Return(tr, nil)

	uc := finish.New(
		trips,
		history,
		tx,
		metrics,
		func() time.Time { return secondFinishTime },
	)
	got, err := uc.Finish(ctx, tripID)
	if !errors.Is(err, domaintrip.ErrTripCompleted) {
		t.Errorf("err = %v, want ErrTripCompleted", err)
	}
	if got != nil {
		t.Errorf("trip = %v, want nil", got)
	}
}
