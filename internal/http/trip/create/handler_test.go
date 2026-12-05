package create_test

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.uber.org/mock/gomock"

	domaintrip "github.com/swokeqq/tripngo.git/internal/domain/trip"
	api "github.com/swokeqq/tripngo.git/internal/generated"
	"github.com/swokeqq/tripngo.git/internal/http/trip/create"
	createuc "github.com/swokeqq/tripngo.git/internal/usecase/trip/create"
)

var (
	startPoint = domaintrip.Coordinates{Latitude: 20, Longitude: 30}
	endPoint   = domaintrip.Coordinates{Latitude: 19, Longitude: 31}
	wantInput  = createuc.Input{
		UserID:     "11111111-1111-4111-8111-111111111111",
		DriverID:   "22222222-2222-4222-8222-222222222222",
		StartPoint: startPoint,
		EndPoint:   endPoint,
		Price:      550,
	}
)

const validRequestBody = `{
    "user_id": "11111111-1111-4111-8111-111111111111",
    "driver_id": "22222222-2222-4222-8222-222222222222",
    "start_point": {"latitude": 20, "longitude": 30},
    "end_point": {"latitude": 19, "longitude": 31},
    "price": 550
	}`

func TestCreateTrip_InvalidJSON(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	h := create.New(uc, slog.New(slog.DiscardHandler))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/trips", strings.NewReader("{"))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	h.CreateTrip(rec, req, api.CreateTripParams{})

	if rec.Code != http.StatusBadRequest {
		t.Errorf("code = %d, want %d", rec.Code, http.StatusBadRequest)
	}
	if rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("header = %s, want %s", rec.Header().Get("Content-Type"), "application/problem+json")
	}
	var body api.Problem
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body %v", err)
	}

	if body.Code != "invalid_request" {
		t.Errorf("code = %q, want %q", body.Code, "invalid_request")
	}
	if int(body.Status) != http.StatusBadRequest {
		t.Errorf("status = %d, want %d", body.Status, http.StatusBadRequest)
	}
}

func TestCreateTrip_Success(t *testing.T) {
	ctrl := gomock.NewController(t)
	uc := NewMockusecase(ctrl)
	h := create.New(uc, slog.New(slog.DiscardHandler))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/trips", strings.NewReader(validRequestBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	createdTrip := &domaintrip.Trip{
		ID:         "33333333-3323-2333-4433-123433333333",
		UserID:     wantInput.UserID,
		DriverID:   wantInput.DriverID,
		StartPoint: wantInput.StartPoint,
		EndPoint:   wantInput.EndPoint,
		Price:      wantInput.Price,
	}

	uc.EXPECT().Create(req.Context(), gomock.Eq(wantInput)).Return(createdTrip, nil)
	h.CreateTrip(rec, req, api.CreateTripParams{})

	if rec.Code != http.StatusCreated {
		t.Fatalf("code = %d, error: %v", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != "application/json" {
		t.Errorf("header = %q, want %q", rec.Header().Get("Content-Type"), "application/json")
	}
	wantLocation := "/api/v1/trips/" + createdTrip.ID
	if rec.Header().Get("Location") != wantLocation {
		t.Errorf("header = %q, want %q", rec.Header().Get("Location"), wantLocation)
	}

	var body api.Trip
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode body %v", err)
	}

	if body.Id.String() != createdTrip.ID {
		t.Errorf("trip_id = %q, want %q", body.Id.String(), createdTrip.ID)
	}
}

func TestCreateTrip_UsecaseErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantDetail string
	}{
		{
			name:       "driver_busy",
			err:        domaintrip.ErrDriverBusy,
			wantStatus: http.StatusConflict,
			wantCode:   "driver_busy",
		},
		{
			name:       "internal_error",
			err:        errors.New("database: internal private information"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
			wantDetail: "internal server error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			uc := NewMockusecase(ctrl)
			h := create.New(uc, slog.New(slog.DiscardHandler))

			req := httptest.NewRequest(http.MethodPost, "/api/v1/trips", strings.NewReader(validRequestBody))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			uc.EXPECT().Create(req.Context(), gomock.Eq(wantInput)).Return(nil, tt.err)

			h.CreateTrip(rec, req, api.CreateTripParams{})
			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			var body api.Problem
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("decode response body %v", err)
			}
			if tt.wantDetail != "" {
				if body.Detail == nil {
					t.Errorf("detail = nil, want %q", tt.wantDetail)
				} else if *body.Detail != tt.wantDetail {
					t.Errorf("detail = %q, want %q", *body.Detail, tt.wantDetail)
				}
			}
			if int(body.Status) != tt.wantStatus {
				t.Errorf("status = %d, want %d", body.Status, tt.wantStatus)
			}
			if body.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", body.Code, tt.wantCode)
			}
			if rec.Header().Get("Content-Type") != "application/problem+json" {
				t.Errorf("header = %q, want \"application/problem+json\"", rec.Header().Get("Content-Type"))
			}
		})
	}
}
