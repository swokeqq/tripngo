package trip_test

import (
	"errors"
	"testing"
	"time"

	"github.com/swokeqq/tripngo.git/internal/domain/trip"
)

var (
	validStartCoords = trip.Coordinates{Latitude: 20, Longitude: 140}
	validEndCoords   = trip.Coordinates{Latitude: 0, Longitude: 100}
	validUserID      = "user1"
	validDriverID    = "driver1"
	validID          = "validId"
	createdAt        = time.Date(2026, time.November, 22, 20, 30, 0, 0, time.UTC)
	finishedAt       = createdAt.Add(time.Hour)
	randomAt         = finishedAt.Add(time.Hour)
)

func TestNewTrip(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		id         string
		userID     string
		driverID   string
		startPoint trip.Coordinates
		endPoint   trip.Coordinates
		price      int64
		at         time.Time
		wantField  string
	}{
		{
			name: "valid",
			id:   validID, userID: validUserID, driverID: validDriverID,
			startPoint: validStartCoords,
			endPoint:   validEndCoords,
			price:      540,
			at:         createdAt,
			wantField:  "",
		},

		{
			name: "empty user_id",
			id:   validID, userID: "", driverID: validDriverID,
			startPoint: validStartCoords,
			endPoint:   validEndCoords,
			price:      200,
			at:         createdAt,
			wantField:  "user_id",
		},

		{
			name: "empty driver_id",
			id:   validID, userID: validUserID, driverID: "",
			startPoint: validStartCoords,
			endPoint:   validEndCoords,
			price:      256,
			at:         createdAt,
			wantField:  "driver_id",
		},

		{
			name: "wrong startpoint latitude",
			id:   validID, userID: validUserID, driverID: validDriverID,
			startPoint: trip.Coordinates{Latitude: -95, Longitude: 1},
			endPoint:   validEndCoords,
			price:      289,
			at:         createdAt,
			wantField:  "start_point.latitude",
		},

		{
			name: "wrong startpoint longitude",
			id:   validID, userID: validUserID, driverID: validDriverID,
			startPoint: trip.Coordinates{Latitude: 0, Longitude: 190},
			endPoint:   validEndCoords,
			price:      301,
			at:         createdAt,
			wantField:  "start_point.longitude",
		},

		{
			name: "wrong endpoint latitude",
			id:   validID, userID: validUserID, driverID: validDriverID,
			startPoint: validStartCoords,
			endPoint:   trip.Coordinates{Latitude: 182, Longitude: -101},
			price:      449,
			at:         createdAt,
			wantField:  "end_point.latitude",
		},

		{
			name: "wrong endpoint longitude",
			id:   validID, userID: validUserID, driverID: validDriverID,
			startPoint: validStartCoords,
			endPoint:   trip.Coordinates{Latitude: 1, Longitude: -201},
			price:      221,
			at:         createdAt,
			wantField:  "end_point.longitude",
		},

		{
			name: "valid endpoint latitude = 90",
			id:   validID, userID: validUserID, driverID: validDriverID,
			startPoint: validStartCoords,
			endPoint:   trip.Coordinates{Latitude: 90, Longitude: -11},
			price:      240,
			at:         createdAt,
			wantField:  "",
		},

		{
			name: "south pole is valid",
			id:   validID, userID: validUserID, driverID: validDriverID,
			startPoint: trip.Coordinates{Latitude: -90},
			endPoint:   validEndCoords,
			price:      240,
			at:         createdAt,
		},
		{
			name: "positive antimeridian is valid",
			id:   validID, userID: validUserID, driverID: validDriverID,
			startPoint: trip.Coordinates{Longitude: 180},
			endPoint:   validEndCoords,
			price:      240,
			at:         createdAt,
		},
		{
			name: "negative antimeridian is valid",
			id:   validID, userID: validUserID, driverID: validDriverID,
			startPoint: validStartCoords,
			endPoint:   trip.Coordinates{Longitude: -180},
			price:      240,
			at:         createdAt,
		},
		{
			name: "free trip",
			id:   validID, userID: validUserID, driverID: validDriverID,
			startPoint: validStartCoords,
			endPoint:   validEndCoords,
			price:      0,
			at:         createdAt,
			wantField:  "",
		},
		{
			name: "negative price",
			id:   validID, userID: validUserID, driverID: validDriverID,
			startPoint: validStartCoords,
			endPoint:   validEndCoords,
			price:      -20,
			at:         createdAt,
			wantField:  "price",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tr, err := trip.New(tt.id, tt.userID, tt.driverID,
				tt.startPoint, tt.endPoint, tt.price, tt.at)

			if tt.wantField != "" {
				var vErr *trip.ValidationError
				if !errors.As(err, &vErr) {
					t.Fatalf("want ValidationError, got %v", err)
				}

				if vErr.Field != tt.wantField {
					t.Errorf("field = %q, want %q", vErr.Field, tt.wantField)
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if tr.ID != tt.id {
				t.Errorf("id = %q, want %q", tr.ID, tt.id)
			}

			if tr.Status != trip.StatusActive {
				t.Errorf("status = %q, want StatusActive", tr.Status)
			}

			if tr.FinishedAt != nil {
				t.Errorf("finished_at = %q, want nil", tr.FinishedAt)
			}

			if !tr.StartedAt.Equal(tt.at) {
				t.Errorf("started_at = %v, want %v", tr.StartedAt, tt.at)
			}
		})
	}
}

func TestTripFinish(t *testing.T) {
	t.Parallel()

	tr, err := trip.New("id1", "user1", "driver1", validStartCoords, validEndCoords, 1000, createdAt)
	if err != nil {
		t.Fatalf("create trip: %v", err)
	}

	if err := tr.Finish(finishedAt); err != nil {
		t.Fatalf("first complete: %v", err)
	}

	if tr.Status != trip.StatusCompleted {
		t.Errorf("status = %q, want StatusCompleted", tr.Status)
	}

	if !tr.UpdatedAt.Equal(finishedAt) {
		t.Errorf("updated_at = %v, want %v", tr.UpdatedAt, finishedAt)
	}

	if tr.FinishedAt == nil || !tr.FinishedAt.Equal(finishedAt) {
		t.Errorf("finished_at = %v, want %v", tr.FinishedAt, finishedAt)
	}

	if err := tr.Finish(randomAt); !errors.Is(err, trip.ErrTripCompleted) {
		t.Errorf("second complete: got %v, want ErrTripCompleted", err)
	}

	if !tr.FinishedAt.Equal(finishedAt) {
		t.Errorf("finished_at = %v, want %v", tr.FinishedAt, finishedAt)
	}

	if !tr.UpdatedAt.Equal(finishedAt) {
		t.Errorf("updated_at = %v, want %v", tr.UpdatedAt, finishedAt)
	}
}
