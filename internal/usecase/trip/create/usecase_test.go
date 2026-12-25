package create_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.uber.org/mock/gomock"

	domaintrip "github.com/swokeqq/tripngo.git/internal/domain/trip"
	"github.com/swokeqq/tripngo.git/internal/model"
	"github.com/swokeqq/tripngo.git/internal/usecase/trip/create"
)

var (
	mockTime   = time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC)
	mockID     = "valid_id"
	startPoint = domaintrip.Coordinates{Latitude: 20, Longitude: 30}
	endPoint   = domaintrip.Coordinates{Latitude: 19, Longitude: 31}
	mockInput  = create.Input{
		UserID:     "user_id",
		DriverID:   "driver_id",
		StartPoint: startPoint,
		EndPoint:   endPoint,
		Price:      550,
	}
	errHistory = errors.New("history mock err")
)

func TestCreate_Success(t *testing.T) {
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

	wantHistory := &model.TripStatusHistory{
		TripID:     mockID,
		FromStatus: nil,
		ToStatus:   string(domaintrip.StatusActive),
		ChangedAt:  mockTime,
	}

	history.EXPECT().Add(txCtx, gomock.Eq(wantHistory)).Return(nil)

	trips.EXPECT().Save(txCtx, gomock.Any()).Return(nil)
	metrics.EXPECT().TripCreated(ctx).Times(1)

	uc := create.New(
		trips,
		history,
		tx,
		metrics,
		func() time.Time { return mockTime },
		func() string { return mockID },
	)
	tr, err := uc.Create(ctx, mockInput)
	if err != nil || tr == nil {
		t.Fatalf("create trip: %v", err)
	}

	if tr.ID != mockID {
		t.Errorf("trip_id = %q, want %q", tr.ID, mockID)
	}
}

func TestCreate_DriverBusy(t *testing.T) {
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

	trips.EXPECT().Save(txCtx, gomock.Any()).Return(domaintrip.ErrDriverBusy)

	uc := create.New(
		trips,
		history,
		tx,
		metrics,
		func() time.Time { return mockTime },
		func() string { return mockID },
	)

	tr, err := uc.Create(ctx, mockInput)
	if !errors.Is(err, domaintrip.ErrDriverBusy) {
		t.Errorf("error = %v, want ErrDriverBusy", err)
	}
	if tr != nil {
		t.Errorf("trip = %v, want nil", tr)
	}
}

func TestCreate_HistoryErr(t *testing.T) {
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

	trips.EXPECT().Save(txCtx, gomock.Any()).Return(nil)
	history.EXPECT().Add(txCtx, gomock.Any()).Return(errHistory)

	uc := create.New(
		trips,
		history,
		tx,
		metrics,
		func() time.Time { return mockTime },
		func() string { return mockID },
	)
	tr, err := uc.Create(ctx, mockInput)
	if !errors.Is(err, errHistory) {
		t.Errorf("err = %v, want history mock err", err)
	}

	if tr != nil {
		t.Errorf("trip = %v, want nil", tr)
	}
}
