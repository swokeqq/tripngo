package domainerror_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	domaintrip "github.com/swokeqq/tripngo.git/internal/domain/trip"
	"github.com/swokeqq/tripngo.git/internal/http/domainerror"
)

func TestProblem(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantDetail string
	}{
		{
			name:       "wrapped trip not found",
			err:        fmt.Errorf("fetch trip: %w", domaintrip.ErrTripNotFound),
			wantStatus: http.StatusNotFound,
			wantCode:   "trip_not_found",
		},
		{
			name:       "driver busy",
			err:        fmt.Errorf("create trip: %w", domaintrip.ErrDriverBusy),
			wantStatus: http.StatusConflict,
			wantCode:   "driver_busy",
		},
		{
			name:       "finished trip",
			err:        fmt.Errorf("finish trip: %w", domaintrip.ErrTripCompleted),
			wantStatus: http.StatusConflict,
			wantCode:   "trip_completed",
		},
		{
			name: "wrapped validation error",
			err: fmt.Errorf("create trip: %w",
				&domaintrip.ValidationError{Field: "price", Reason: "must be non-negative"}),
			wantStatus: http.StatusBadRequest,
			wantCode:   "invalid_request",
			wantDetail: "price: must be non-negative",
		},
		{
			name:       "internal error",
			err:        errors.New("database: private diagnostic text"),
			wantStatus: http.StatusInternalServerError,
			wantCode:   "internal_error",
			wantDetail: "internal server error",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, body := domainerror.Problem(tt.err)

			if tt.wantDetail != "" {
				if body.Detail == nil {
					t.Errorf("detail = nil, want %q", tt.wantDetail)
				} else if *body.Detail != tt.wantDetail {
					t.Errorf("detail = %q, want %q", *body.Detail, tt.wantDetail)
				}
			}

			if int(body.Status) != tt.wantStatus {
				t.Errorf("status = %v, want status = %v", int(body.Status), tt.wantStatus)
			}
			if status != tt.wantStatus {
				t.Errorf("status = %v, want status = %v", status, tt.wantStatus)
			}
			if body.Code != tt.wantCode {
				t.Errorf("code = %v, want code = %v", body.Code, tt.wantCode)
			}
		})
	}
}
