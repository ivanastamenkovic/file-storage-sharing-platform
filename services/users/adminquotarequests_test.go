package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

type fakeAllRequests struct {
	calls  int
	status string
}

func (f *fakeAllRequests) ListAll(ctx context.Context, status string) ([]QuotaRequestWithUser, error) {
	f.calls++
	f.status = status
	return []QuotaRequestWithUser{}, nil
}

func TestAdminQuotaRequestsStatusFilter(t *testing.T) {
	tests := []struct {
		status     string
		wantStatus int
	}{
		{"", http.StatusOK},
		{"PENDING", http.StatusOK},
		{"APPROVED", http.StatusOK},
		{"REJECTED", http.StatusOK},
		{"pending", http.StatusBadRequest},
		{"DELETED", http.StatusBadRequest},
		{`{"$ne":""}`, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			store := &fakeAllRequests{}
			svc := &adminQuotaRequestsService{requests: store}
			rec := httptest.NewRecorder()
			svc.list(rec, httptest.NewRequest(http.MethodGet, "/admin/quota-requests?status="+url.QueryEscape(tt.status), nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("got %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus == http.StatusOK && (store.calls != 1 || store.status != tt.status) {
				t.Errorf("store called %d times with status %q", store.calls, store.status)
			}
			if tt.wantStatus != http.StatusOK && store.calls != 0 {
				t.Error("an invalid status must not reach the database")
			}
		})
	}
}
