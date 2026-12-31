package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

type fakeQuotaRequests struct {
	created []*model.QuotaRequest
}

func (s *fakeQuotaRequests) Create(ctx context.Context, request *model.QuotaRequest) error {
	for _, existing := range s.created {
		if existing.UserID == request.UserID && existing.Status == model.QuotaRequestPending {
			return model.ErrQuotaRequestPending
		}
	}
	s.created = append(s.created, request)
	return nil
}

func (s *fakeQuotaRequests) ListByUser(ctx context.Context, userID string) ([]model.QuotaRequest, error) {
	result := []model.QuotaRequest{}
	for _, request := range s.created {
		if request.UserID == userID {
			result = append(result, *request)
		}
	}
	return result, nil
}

func sendQuotaRequest(svc *quotaRequestService, body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	svc.create(rec, httptest.NewRequest(http.MethodPost, "/quota-requests", strings.NewReader(body)))
	return rec
}

func TestCreateQuotaRequest(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{"higher than current", `{"quotaBytes": 101}`, http.StatusCreated},
		{"exactly the maximum", `{"quotaBytes": 500}`, http.StatusCreated},
		{"over the maximum", `{"quotaBytes": 501}`, http.StatusBadRequest},
		{"same as current", `{"quotaBytes": 100}`, http.StatusBadRequest},
		{"negative", `{"quotaBytes": -1}`, http.StatusBadRequest},
		{"missing value", `{}`, http.StatusBadRequest},
		{"decimal number", `{"quotaBytes": 150.5}`, http.StatusBadRequest},
		{"text", `{"quotaBytes": "200"}`, http.StatusBadRequest},
		{"too big for int64", `{"quotaBytes": 99999999999999999999}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeQuotaRequests{}
			svc := &quotaRequestService{
				requests: store,
				currentUser: func(http.ResponseWriter, *http.Request) (*model.User, bool) {
					return &model.User{ID: "u1", StorageQuotaBytes: 100}, true
				},
				maxQuota: 500,
			}

			rec := sendQuotaRequest(svc, tt.body)

			if rec.Code != tt.wantStatus {
				t.Fatalf("got %d, want %d: %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if tt.wantStatus != http.StatusCreated {
				if len(store.created) != 0 {
					t.Error("an invalid request must not be stored")
				}
				return
			}
			got := store.created[0]
			if got.ID == "" || got.UserID != "u1" || got.CurrentQuotaBytes != 100 || got.Status != model.QuotaRequestPending || got.CreatedAt.IsZero() {
				t.Errorf("unexpected request: %+v", got)
			}
			if rec := sendQuotaRequest(svc, tt.body); rec.Code != http.StatusConflict {
				t.Errorf("second pending request: got %d, want %d", rec.Code, http.StatusConflict)
			}
		})
	}
}

func TestListQuotaRequestsReturnsOnlyOwn(t *testing.T) {
	store := &fakeQuotaRequests{created: []*model.QuotaRequest{
		{ID: "r1", UserID: "u1", Status: model.QuotaRequestPending},
		{ID: "r2", UserID: "u2", Status: model.QuotaRequestPending},
	}}
	tests := []struct {
		userID string
		want   int
	}{
		{"u1", 1},
		{"u3", 0},
	}
	for _, tt := range tests {
		svc := &quotaRequestService{
			requests: store,
			currentUser: func(http.ResponseWriter, *http.Request) (*model.User, bool) {
				return &model.User{ID: tt.userID}, true
			},
		}
		rec := httptest.NewRecorder()
		svc.list(rec, httptest.NewRequest(http.MethodGet, "/quota-requests?userId=u2", nil))

		var got struct {
			Requests []model.QuotaRequest `json:"requests"`
		}
		if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if rec.Code != http.StatusOK || got.Requests == nil || len(got.Requests) != tt.want {
			t.Fatalf("%s: got %d and %+v, want %d requests", tt.userID, rec.Code, got.Requests, tt.want)
		}
		for _, request := range got.Requests {
			if request.UserID != tt.userID {
				t.Errorf("%s sees a request of %s", tt.userID, request.UserID)
			}
		}
	}
}
