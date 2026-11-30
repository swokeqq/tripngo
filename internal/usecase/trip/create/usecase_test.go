package create_test

import (
	"context"
	"testing"
	"time"

	domaintrip "github.com/swokeqq/tripngo.git/internal/domain/trip"
	"github.com/swokeqq/tripngo.git/internal/usecase/trip/create"
	"go.uber.org/mock/gomock"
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
)

func TestCreate_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	trips := NewMocktripRepository(ctrl)
	history := NewMockhistoryRepository(ctrl)
	tx := NewMocktxManager(ctrl)

	ctx := context.Background()
	txCtx, cancel := context.WithCancel(ctx)
	t.Cleanup(cancel)

	tx.EXPECT().Do(ctx, gomock.Any()).DoAndReturn(
		func(_ context.Context, run func(context.Context) error) error {
			return run(txCtx)
		},
	)

	trips.EXPECT().Save(txCtx, gomock.Any()).Return(nil)
	history.EXPECT().Add(txCtx, gomock.Any()).Return(nil)

	uc := create.New(trips, history, tx, func() time.Time { return mockTime }, func() string { return mockID })
	trip, err := uc.Create(ctx, mockInput)
	if err != nil || trip == nil {
		t.Fatalf("create trip: %v", err)
	}

	if trip.ID != mockID {
		t.Errorf("trip_id = %q, want %q", trip.ID, mockID)
	}
}
