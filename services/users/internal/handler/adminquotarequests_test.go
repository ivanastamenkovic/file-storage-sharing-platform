package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/ivanastamenkovic/file-storage-sharing-platform/services/users/internal/model"
)

type fakeAllRequests struct {
	calls   int
	status  string
	request model.QuotaRequest
}

func (f *fakeAllRequests) ListAll(ctx context.Context, status string) ([]model.QuotaRequestWithUser, error) {
	f.calls++
	f.status = status
	return []model.QuotaRequestWithUser{}, nil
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

func (f *fakeAllRequests) Decide(ctx context.Context, id, status, adminID string, now time.Time) (*model.QuotaRequest, error) {
	if id != f.request.ID {
		return nil, model.ErrQuotaRequestNotFound
	}
	if f.request.Status != model.QuotaRequestPending {
		return nil, model.ErrQuotaRequestDecided
	}
	f.request.Status, f.request.DecidedBy, f.request.DecidedAt = status, adminID, &now
	decided := f.request
	return &decided, nil
}

func (f *fakeAllRequests) Reopen(ctx context.Context, id string) error {
	f.request.Status, f.request.DecidedBy, f.request.DecidedAt = model.QuotaRequestPending, "", nil
	return nil
}

type fakeQuotas struct {
	quota int64
	err   error
}

func (f *fakeQuotas) SetQuota(ctx context.Context, id string, quotaBytes int64) error {
	if f.err != nil {
		return f.err
	}
	f.quota = quotaBytes
	return nil
}

func TestDecideQuotaRequest(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		before     string
		body       string
		quotaErr   error
		wantCode   int
		wantStatus string
		wantQuota  int64
	}{
		{"approve", "r1", "PENDING", `{"status":"APPROVED"}`, nil, http.StatusOK, "APPROVED", 200},
		{"reject", "r1", "PENDING", `{"status":"REJECTED"}`, nil, http.StatusOK, "REJECTED", 100},
		{"already rejected", "r1", "REJECTED", `{"status":"APPROVED"}`, nil, http.StatusConflict, "REJECTED", 100},
		{"unknown request", "r2", "PENDING", `{"status":"APPROVED"}`, nil, http.StatusNotFound, "PENDING", 100},
		{"unknown status", "r1", "PENDING", `{"status":"PENDING"}`, nil, http.StatusBadRequest, "PENDING", 100},
		{"invalid body", "r1", "PENDING", `oops`, nil, http.StatusBadRequest, "PENDING", 100},
		{"quota not saved", "r1", "PENDING", `{"status":"APPROVED"}`, errors.New("database is down"), http.StatusInternalServerError, "PENDING", 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := &fakeAllRequests{request: model.QuotaRequest{ID: "r1", UserID: "u1", RequestedQuotaBytes: 200, Status: tt.before}}
			users := &fakeQuotas{quota: 100, err: tt.quotaErr}
			svc := &adminQuotaRequestsService{requests: requests, users: users}
			guard := &adminGuard{currentUser: func(http.ResponseWriter, *http.Request) (*model.User, bool) {
				return &model.User{ID: "admin-1", Role: model.RoleAdmin}, true
			}}
			mux := http.NewServeMux()
			mux.HandleFunc("POST /admin/quota-requests/{id}/decision", svc.decide)

			rec := httptest.NewRecorder()
			guard.protect(mux).ServeHTTP(rec, httptest.NewRequest(http.MethodPost,
				"/admin/quota-requests/"+tt.id+"/decision", strings.NewReader(tt.body)))

			if rec.Code != tt.wantCode {
				t.Fatalf("got %d, want %d: %s", rec.Code, tt.wantCode, rec.Body)
			}
			if requests.request.Status != tt.wantStatus {
				t.Errorf("status: got %s, want %s", requests.request.Status, tt.wantStatus)
			}
			if users.quota != tt.wantQuota {
				t.Errorf("quota: got %d, want %d", users.quota, tt.wantQuota)
			}
			if tt.wantCode == http.StatusOK && (requests.request.DecidedBy != "admin-1" || requests.request.DecidedAt == nil) {
				t.Errorf("administrator and time are not stored: %+v", requests.request)
			}
		})
	}
}
