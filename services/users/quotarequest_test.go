package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeQuotaRequests struct {
	created []*QuotaRequest
}

func (s *fakeQuotaRequests) Create(ctx context.Context, request *QuotaRequest) error {
	for _, existing := range s.created {
		if existing.UserID == request.UserID && existing.Status == QuotaRequestPending {
			return ErrQuotaRequestPending
		}
	}
	s.created = append(s.created, request)
	return nil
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
				currentUser: func(http.ResponseWriter, *http.Request) (*User, bool) {
					return &User{ID: "u1", StorageQuotaBytes: 100}, true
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
			if got.ID == "" || got.UserID != "u1" || got.CurrentQuotaBytes != 100 || got.Status != QuotaRequestPending || got.CreatedAt.IsZero() {
				t.Errorf("unexpected request: %+v", got)
			}
			if rec := sendQuotaRequest(svc, tt.body); rec.Code != http.StatusConflict {
				t.Errorf("second pending request: got %d, want %d", rec.Code, http.StatusConflict)
			}
		})
	}
}
