package get_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"go.uber.org/mock/gomock"

	domaintrip "github.com/swokeqq/tripngo.git/internal/domain/trip"
	api "github.com/swokeqq/tripngo.git/internal/generated"
	"github.com/swokeqq/tripngo.git/internal/http/trip/get"
)

var tripID = uuid.MustParse("11111111-2222-4111-8111-111111111111")

func TestGetTrip_TripNotFound(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	h := get.New(uc, slog.New(slog.DiscardHandler))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/trips/"+tripID.String(), nil)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	uc.EXPECT().GetByID(req.Context(), tripID.String()).Return(nil, domaintrip.ErrTripNotFound)

	h.GetTrip(rec, req, tripID)
	if rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("header = %s, want %s", rec.Header().Get("Content-Type"), "application/problem+json")
	}
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}

	var body api.Problem
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body: %v", err)
	}
	if body.Code != "trip_not_found" {
		t.Errorf("code = %s, want \"trip_not_found\"", body.Code)
	}
	if body.Status != http.StatusNotFound {
		t.Errorf("status = %d, want %d", body.Status, http.StatusNotFound)
	}
}
