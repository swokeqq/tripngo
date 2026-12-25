package get_test

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/mock/gomock"

	domaintrip "github.com/swokeqq/tripngo.git/internal/domain/trip"
	"github.com/swokeqq/tripngo.git/internal/usecase/trip/get"
)

const tripID = "trip_id"

func TestGet_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	trips := NewMocktripRepository(ctrl)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	wantTrip := domaintrip.Trip{
		ID: tripID,
	}
	trips.EXPECT().GetByID(ctx, tripID).Return(&wantTrip, nil)

	uc := get.New(trips)
	got, err := uc.GetByID(ctx, tripID)
	if err != nil {
		t.Fatalf("get trip %v", err)
	}
	if got != &wantTrip {
		t.Fatalf("trip pointer = %p, want %p", got, &wantTrip)
	}
}

func TestGet_NotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	trips := NewMocktripRepository(ctrl)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	trips.EXPECT().GetByID(ctx, tripID).Return(nil, domaintrip.ErrTripNotFound)

	uc := get.New(trips)
	got, err := uc.GetByID(ctx, tripID)
	if !errors.Is(err, domaintrip.ErrTripNotFound) {
		t.Errorf("err = %v, want ErrTripNotFound", err)
	}
	if got != nil {
		t.Errorf("trip = %v, want nil", got)
	}
}
