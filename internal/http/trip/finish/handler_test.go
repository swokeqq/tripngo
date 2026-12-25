package finish_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	domaintrip "github.com/swokeqq/tripngo.git/internal/domain/trip"
	api "github.com/swokeqq/tripngo.git/internal/generated"
	"github.com/swokeqq/tripngo.git/internal/http/trip/finish"
)

var (
	tripID     = uuid.MustParse("11111111-2222-4111-8111-111111111111")
	userID     = uuid.MustParse("22222222-3333-4111-8111-111111111111")
	driverID   = uuid.MustParse("44444444-2312-4111-8111-111111111111")
	startPoint = domaintrip.Coordinates{Latitude: 20, Longitude: 30}
	endPoint   = domaintrip.Coordinates{Latitude: 19, Longitude: 31}
	price      = 1000
	createdAt  = time.Date(2026, 12, 7, 23, 30, 0, 0, time.UTC)
	finishedAt = createdAt.Add(time.Hour)
)

func TestFinishTrip_AlreadyCompleted(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	h := finish.New(uc, slog.New(slog.DiscardHandler))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/trips/"+tripID.String()+"/finish", nil)
	rec := httptest.NewRecorder()

	uc.EXPECT().Finish(req.Context(), tripID.String()).Return(nil, domaintrip.ErrTripCompleted)
	h.FinishTrip(rec, req, tripID)

	if rec.Code != http.StatusConflict {
		t.Fatalf("code = %d, error: %v", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("header = %s, want \"application/problem+json\"", rec.Header().Get("Content-Type"))
	}

	var body api.Problem
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Code != "trip_completed" {
		t.Errorf("code = %s, want trip_completed", body.Code)
	}
	if body.Status != http.StatusConflict {
		t.Errorf("status = %d, want %d", body.Status, http.StatusConflict)
	}
}

func TestFinishTrip_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	h := finish.New(uc, slog.New(slog.DiscardHandler))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/trips/"+tripID.String()+"/finish", nil)
	rec := httptest.NewRecorder()

	finishedTrip, err := domaintrip.New(
		tripID.String(), userID.String(), driverID.String(),
		startPoint, endPoint, int64(price), createdAt,
	)
	if err != nil {
		t.Fatalf("create trip %v", err)
	}
	if err := finishedTrip.Finish(finishedAt); err != nil {
		t.Fatalf("finish trip err: %v", err)
	}

	uc.EXPECT().Finish(req.Context(), tripID.String()).Return(finishedTrip, nil)
	h.FinishTrip(rec, req, tripID)

	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, err: %v", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("header = %s, want application/json", rec.Header().Get("Content-Type"))
	}

	var body api.Trip
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}

	if body.Id != tripID {
		t.Errorf("trip_id = %q, want %q", body.Id, tripID)
	}
	if body.Status != api.Completed {
		t.Errorf("status = %s, want %s", body.Status, api.Completed)
	}
	if body.FinishedAt == nil {
		t.Fatalf("finished_at = nil, want %v", finishedAt)
	}
	if !body.FinishedAt.Equal(finishedAt) {
		t.Errorf("finished_at = %v, want %v", body.FinishedAt, finishedAt)
	}
}
